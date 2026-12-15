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

func evergrandeHostingFixture(t *testing.T, prefix string) (*Engine, EvergrandeHostingRules, map[string]func() *storage.Role) {
	t.Helper()
	e := teamPveTestEngine(t)
	rules := EvergrandeHostingRules{ActivityID: 865, Begin: e.Sec() - 100, End: e.Sec() + 3600, Limit: 1}
	initial := map[string]func() *storage.Role{}
	members := map[int64]UnionMember{}
	for id := int64(1); id <= 3; id++ {
		id := id
		account := fmt.Sprintf("%s/member-%d", prefix, id)
		job := int64(3)
		if id == 1 {
			job = 1
		}
		members[id] = UnionMember{ID: id, Account: account, Job: job}
		initial[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 6000), 1)
			r.Set(Key(13005, 156103), id*100)
			return r
		}
	}
	initial[prefix+"/world"] = func() *storage.Role {
		return &storage.Role{ID: 900001, Account: prefix + "/world", Attributes: map[string]any{}}
	}
	initial[prefix+"/unions"] = func() *storage.Role {
		r := &storage.Role{ID: 900002, Account: prefix + "/unions", Attributes: map[string]any{}}
		if err := writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{77: {ID: 77, Members: members}}}); err != nil {
			panic(err)
		}
		if err := writePrivate(r, "evergrande:union-snapshot:865", EvergrandeUnionSnapshot{Begin: rules.Begin, LockedAt: rules.Begin + 1, Registry: UnionRegistry{Guilds: map[int64]*UnionData{77: {ID: 77, Members: members}}}}); err != nil {
			panic(err)
		}
		return r
	}
	return e, rules, initial
}

func TestEvergrandeHostingOwnershipCASAndPersistence(t *testing.T) {
	const prefix = "evergrande-hosting-offline"
	e, rules, initial := evergrandeHostingFixture(t, prefix)
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	call := func(actor int64, op string, target, kind, old int64) (map[string]*storage.Role, any, error) {
		var out any
		r, err := s.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var er error
			out, er = e.EvergrandeHosting(roles[prefix+"/world"], roles[prefix+"/unions"], roles[fmt.Sprintf("%s/member-%d", prefix, actor)], roles, rules, op, gameconfig.Row{"activityId": int64(865), "unionId": int64(77), "memberId": target, "type": kind, "oldState": old})
			return er
		})
		return r, out, err
	}
	if _, _, err = call(2, "modifyHosting", 2, 1, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(3, "modifyHosting", 2, 2, 1); !IsRefusal(err) {
		t.Fatal("nonmanager approved", err)
	}
	r, raw, err := call(1, "modifyHosting", 2, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	infos := raw.(map[string]any)["infos"].([]EvergrandeHostingInfo)
	wire, marshalErr := json.Marshal(raw)
	fixture, fixtureErr := os.ReadFile("../../testdata/evergrande-hosting.json")
	var normalized any
	if marshalErr != nil || fixtureErr != nil || json.Unmarshal(fixture, &normalized) != nil {
		t.Fatal("native fixture unavailable", marshalErr, fixtureErr)
	}
	canonical, _ := json.Marshal(normalized)
	if string(wire) != string(canonical) {
		// Field order is immaterial to the native map decoder.
		var actual any
		if json.Unmarshal(wire, &actual) != nil {
			t.Fatal("invalid emitted JSON")
		}
		wire, _ = json.Marshal(actual)
		if string(wire) != string(canonical) {
			t.Fatalf("native fixture changed: %s", wire)
		}
	}
	if len(infos) != 1 || infos[0].State != 2 || infos[0].Money != 200 || Get(r[prefix+"/member-2"], 14181) != 2 {
		t.Fatal("native output", infos)
	}
	if _, _, err = call(1, "modifyHosting", 2, 2, 1); !IsRefusal(err) {
		t.Fatal("stale approval", err)
	}
	if _, _, err = call(3, "modifyHosting", 3, 1, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(1, "modifyHosting", 3, 2, 1); !IsRefusal(err) {
		t.Fatal("capacity bypass", err)
	}
	if _, _, err = call(3, "modifyHosting", 2, 3, 2); !IsRefusal(err) {
		t.Fatal("foreign cancellation", err)
	}
	if _, _, err = call(2, "modifyHosting", 2, 3, 2); err != nil {
		t.Fatal(err)
	}
	r, _, err = call(1, "modifyHosting", 3, 2, 1)
	if err != nil || Get(r[prefix+"/member-3"], 14181) != 2 {
		t.Fatal(err)
	}
	// Closed schedule and malformed participant sets cannot create rights.
	rules.End = e.Sec()
	if _, _, err = call(2, "modifyHosting", 2, 1, 0); !IsRefusal(err) {
		t.Fatal("closed hosting", err)
	}
	loaded, err := s.LoadOrCreate(prefix+"/member-3", initial[prefix+"/member-3"])
	if err != nil || Get(loaded, 14181) != 2 {
		t.Fatal("reopen projection", err)
	}
	if Get(loaded, Key(13005, 156103)) != 300 {
		t.Fatal("hosting moved assets")
	}
}

func TestEvergrandeHostingMySQLConcurrentApproval(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL configuration not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("cannot read isolated MySQL configuration")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing non-isolated database target")
	}
	prefix := fmt.Sprintf("stage2-b-evergrande-%d", time.Now().UnixNano())
	e, rules, initial := evergrandeHostingFixture(t, prefix)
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
	call := func(store *storage.Store, actor, target, kind, old int64) error {
		_, er := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			_, er := e.EvergrandeHosting(roles[prefix+"/world"], roles[prefix+"/unions"], roles[fmt.Sprintf("%s/member-%d", prefix, actor)], roles, rules, "modifyHosting", gameconfig.Row{"activityId": int64(865), "unionId": int64(77), "memberId": target, "type": kind, "oldState": old})
			return er
		})
		return er
	}
	if err = call(s, 2, 2, 1, 0); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 == 1 {
				store = s2
			}
			errs <- call(store, 1, 2, 2, 1)
		}(i)
	}
	wg.Wait()
	close(errs)
	success, refused := 0, 0
	for er := range errs {
		if er == nil {
			success++
		} else if IsRefusal(er) {
			refused++
		} else {
			t.Fatal(er)
		}
	}
	if success != 1 || refused != 7 {
		t.Fatalf("approval counts %d/%d", success, refused)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(prefix+"/member-2", initial[prefix+"/member-2"])
	if err != nil || Get(r, 14181) != 2 || Get(r, Key(13005, 156103)) != 200 {
		t.Fatal("MySQL reopened state/asset mismatch", err)
	}
	t.Log("isolated MySQL: two stores, eight approvals, one commit; reopened hosting state and inventory match")
}

func TestEvergrandeHostingCutoffSnapshotRequired(t *testing.T) {
	const prefix = "evergrande-cutoff"
	e, rules, initial := evergrandeHostingFixture(t, prefix)
	roles := map[string]*storage.Role{}
	for key, create := range initial {
		roles[key] = create()
	}
	unionRole := roles[prefix+"/unions"]
	call := func() error {
		_, err := e.EvergrandeHosting(roles[prefix+"/world"], unionRole, roles[prefix+"/member-2"], roles, rules, "hostingInfos", gameconfig.Row{"activityId": int64(865), "unionId": int64(77)})
		return err
	}
	// Leaving today's guild does not rewrite a previously captured cutoff list.
	if err := writePrivate(unionRole, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{}}); err != nil {
		t.Fatal(err)
	}
	if err := call(); err != nil {
		t.Fatal("current guild changed historical activity membership", err)
	}
	key := "evergrande:union-snapshot:865"
	snapshot, err := readPrivate[EvergrandeUnionSnapshot](unionRole, key)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Begin--
	if err := writePrivate(unionRole, key, snapshot); err != nil {
		t.Fatal(err)
	}
	if err := call(); !IsRefusal(err) {
		t.Fatal("previous activity snapshot accepted", err)
	}
	if err := writePrivate(unionRole, key, EvergrandeUnionSnapshot{}); err != nil {
		t.Fatal(err)
	}
	if err := call(); !IsRefusal(err) {
		t.Fatal("missing cutoff snapshot accepted", err)
	}
}
