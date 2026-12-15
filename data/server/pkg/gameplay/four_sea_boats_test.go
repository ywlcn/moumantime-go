package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func fourSeaBoatFixture(t *testing.T, account string) (*Engine, FourSeaBoatRules, func() *storage.Role) {
	t.Helper()
	e := teamPveTestEngine(t)
	rules := FourSeaBoatRules{Begin: e.Sec() - 100, End: e.Sec() + 3600, Boats: map[int64]FourSeaBoatRule{1: {Type: 1, UnlockScore: 0}, 2: {Type: 2, UnlockScore: 100}, 3: {Type: 3, UnlockScore: 101}}}
	create := func() *storage.Role {
		r := &storage.Role{ID: 1, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 2066), 1)
		r.Set(Key(13005, 125011), 999)
		if err := writePrivate(r, "fourSea:boats:866", FourSeaBoatProgress{Begin: rules.Begin, Integral: 100, Current: 1, Unlocked: map[int64]bool{1: true}}); err != nil {
			panic(err)
		}
		return r
	}
	return e, rules, create
}

func TestFourSeaBoatsThresholdPersistenceAndConsumer(t *testing.T) {
	const account = "four-sea-boats-offline"
	e, rules, create := fourSeaBoatFixture(t, account)
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	call := func(op string, boat int64) error {
		_, er := s.TransactionMany(map[string]func() *storage.Role{account: create}, func(rs map[string]*storage.Role) error {
			_, er := e.FourSeaBoats(rs[account], rules, op, gameconfig.Row{"activityId": int64(866), "boatId": boat})
			return er
		})
		return er
	}
	if err := call("selectBoat", 2); !IsRefusal(err) {
		t.Fatal("locked selection", err)
	}
	if err := call("unlockBoat", 3); !IsRefusal(err) {
		t.Fatal("inventory accepted as period integral", err)
	}
	if err := call("unlockBoat", 2); err != nil {
		t.Fatal(err)
	}
	if err := call("unlockBoat", 2); !IsRefusal(err) {
		t.Fatal("replay unlocked", err)
	}
	if err := call("selectBoat", 2); err != nil {
		t.Fatal(err)
	}
	r, err := s.LoadOrCreate(account, create)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[FourSeaBoatProgress](r, "fourSea:boats:866")
	if err != nil {
		t.Fatal(err)
	}
	if p.Current != 2 || !p.Unlocked[2] || p.Integral != 100 || Get(r, Key(13005, 125011)) != 999 {
		t.Fatal("score spent or progress lost", p)
	}
	actual := map[string]any{"integral": p.Integral, "unlockScore": rules.Boats[2].UnlockScore, "unlocked": Get(r, Key(9125, 2)) == 1, "current": Get(r, 10125)}
	wire, _ := json.Marshal(actual)
	fixture, err := os.ReadFile("../../testdata/four-sea-boats.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected any
	if err = json.Unmarshal(fixture, &expected); err != nil {
		t.Fatal(err)
	}
	canonical, _ := json.Marshal(expected)
	if string(wire) != string(canonical) {
		t.Fatalf("native fixture differs: %s", wire)
	}
	rules.Begin--
	if err := call("selectBoat", 1); !IsRefusal(err) {
		t.Fatal("stale period reused", err)
	}
}

func TestFourSeaBoatsMySQLConcurrentUnlock(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL configuration not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("cannot read isolated configuration")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing non-isolated database")
	}
	account := fmt.Sprintf("stage2-b-four-sea-%d", time.Now().UnixNano())
	e, rules, create := fourSeaBoatFixture(t, account)
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s2, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 == 1 {
				store = s2
			}
			_, err := store.TransactionMany(map[string]func() *storage.Role{account: create}, func(rs map[string]*storage.Role) error {
				_, er := e.FourSeaBoats(rs[account], rules, "unlockBoat", gameconfig.Row{"activityId": int64(866), "boatId": int64(2)})
				return er
			})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success, refused := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if IsRefusal(err) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || refused != 7 {
		t.Fatalf("unlock commits/refusals %d/%d", success, refused)
	}
	s3, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	r, err := s3.LoadOrCreate(account, create)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[FourSeaBoatProgress](r, "fourSea:boats:866")
	if err != nil || !p.Unlocked[2] || p.Integral != 100 || Get(r, Key(13005, 125011)) != 999 {
		t.Fatal("reopened score/unlock mismatch", err)
	}
	t.Log("isolated MySQL: two stores, eight unlocks, one commit; reopened unlock and integral match")
}
