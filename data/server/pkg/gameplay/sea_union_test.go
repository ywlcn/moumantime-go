package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func seaUnionFixture(t *testing.T) (*Engine, *storage.Role, *storage.Role, *storage.Role, *storage.Role) {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	role := func(id int64, account string) *storage.Role {
		r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 6141), 1)
		r.Set(1061, 1)
		r.Set(5001, 1751)
		r.Set(Key(1022, 102001), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(3061, e.Sec()-366*86400)
		r.Set(Key(13005, 171001), 100)
		return r
	}
	captain := role(1, "sea-captain")
	donor := role(2, "sea-donor")
	shared := role(100, "sea-world")
	unions := role(101, "sea-unions")
	g := &UnionData{ID: 55, Level: 6, Leader: captain.ID, Members: map[int64]UnionMember{}}
	for i := int64(1); i <= 20; i++ {
		account := fmt.Sprintf("fixture-member-%d", i)
		if i == 1 {
			account = captain.Account
		}
		if i == 2 {
			account = donor.Account
		}
		g.Members[i] = UnionMember{ID: i, Account: account, Joined: e.Sec() - 2*86400}
	}
	if err = writePrivate(unions, "unions", &UnionRegistry{NextID: 56, Guilds: map[int64]*UnionData{55: g}}); err != nil {
		t.Fatal(err)
	}
	return e, shared, unions, captain, donor
}

func TestSeaUnionPreparationDonationRealInventoryAndGuards(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	out, err := e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	out, err = e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	list := out.(map[string]any)["list"].([]*SeaUnionSlot)
	if len(list) != 5 || len(list[0].AwardData.IDs) == 0 || list[0].Members[0] != c.ID {
		t.Fatal("no real configured fleet manifest")
	}
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "donate", gameconfig.Row{"uuid": uuid, "itemId": 171001, "count": 2}); err != nil {
		t.Fatal(err)
	}
	if Get(d, Key(13005, 171001)) != 97 {
		t.Fatal("donation not deducted")
	}
	if _, err = e.SeaUnion(w, u, d, nil, "donate", gameconfig.Row{"uuid": uuid, "itemId": 171001, "count": 1}); !IsRefusal(err) {
		t.Fatal("donation cap bypass", err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "getDonation", gameconfig.Row{"uuid": uuid}); !IsRefusal(err) {
		t.Fatal("noncaptain stole donation", err)
	}
	out, err = e.SeaUnion(w, u, c, nil, "getDonation", gameconfig.Row{"uuid": uuid})
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["awardData"].(*Award).Counts[0] != 3 || Get(c, Key(13005, 171001)) != 103 {
		t.Fatal("captain payout wrong")
	}
	out, err = e.SeaUnion(w, u, c, nil, "getDonation", gameconfig.Row{"uuid": uuid})
	if err != nil || len(out.(map[string]any)["awardData"].(*Award).IDs) != 0 {
		t.Fatal("duplicate captain payout", err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 3, "donateCount": 0}); !IsRefusal(err) {
		t.Fatal("duplicate boarding", err)
	}
}

func TestSeaUnionMySQLConcurrentDonationRollbackAndReopen(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if cfg != "" {
		b = open()
		defer b.Close()
	}
	suffix := fmt.Sprintf("-%d", time.Now().UnixNano())
	for _, r := range []*storage.Role{w, u, c, d} {
		r.Account += suffix
		r.ID += time.Now().UnixNano() % 100000000000
	}
	// Re-key the fixture registry to the real identities persisted for this run.
	registry, _ := ReadUnions(u)
	g := registry.Guilds[55]
	delete(g.Members, 1)
	delete(g.Members, 2)
	g.Leader = c.ID
	g.Members[c.ID] = UnionMember{ID: c.ID, Account: c.Account, Joined: e.Sec() - 2*86400}
	g.Members[d.ID] = UnionMember{ID: d.ID, Account: d.Account, Joined: e.Sec() - 2*86400}
	if err := writePrivate(u, "unions", registry); err != nil {
		t.Fatal(err)
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, c, d} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	mutate := func(s *storage.Store, actor string, op string, args gameconfig.Row, abort bool) error {
		_, err := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
			_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[actor], roles[c.Account], op, args)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("commit failure fixture")
			}
			return nil
		})
		return err
	}
	if err := mutate(a, c.Account, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}, false); err != nil {
		t.Fatal(err)
	}
	saved, err := a.LoadOrCreate(w.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](saved, seaUnionKey)
	uuid := fleets[55].UUID
	if err = mutate(a, d.Account, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 0}, false); err != nil {
		t.Fatal(err)
	}
	args := gameconfig.Row{"uuid": uuid, "itemId": 171001, "count": 1}
	if err = mutate(a, d.Account, "donate", args, true); err == nil || IsRefusal(err) {
		t.Fatal("did not reach abort", err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- mutate(s, d.Account, "donate", args, false) }()
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		if err != nil && !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	r, err := b.LoadOrCreate(d.Account, nil)
	if err != nil || Get(r, Key(13005, 171001)) != 97 {
		t.Fatal("concurrent cap/rollback wrong", err)
	}
	ch = make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- mutate(s, c.Account, "getDonation", gameconfig.Row{"uuid": uuid}, false)
		}()
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		if err != nil {
			t.Fatal(err)
		}
	}
	r, err = b.LoadOrCreate(c.Account, nil)
	if err != nil || Get(r, Key(13005, 171001)) != 103 {
		t.Fatal("duplicate payout", err)
	}
	before, _ := json.Marshal(r.Attributes)
	reopened := open()
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(c.Account, nil)
	after, _ := json.Marshal(r.Attributes)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("reopen mismatch", err)
	}
}
