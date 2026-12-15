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

func TestSeaUnionRefreshEvolutionStashRealCost(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 0}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err = e.SeaUnion(w, u, c, nil, "refreshUnionShip", gameconfig.Row{"uuid": uuid}); err != nil {
			t.Fatalf("refresh %d: %v", i, err)
		}
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f := fleets[55]
	if Get(c, Key(13005, 171001)) != 50 || f.RefreshCount != 10 || f.List[0].ShipID != 8 || f.Score <= 0 {
		t.Fatal("no real evolution cost/score")
	}
	if len(f.List[1].Members) != 1 || f.List[1].Members[0] != d.ID {
		t.Fatal("refresh lost passenger")
	}
	stored, _ := json.Marshal(f.List)
	if _, err = e.SeaUnion(w, u, c, nil, "stashUnionReward", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, c, nil, "refreshUnionShip", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, c, nil, "restoreUnionReward", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	restored, _ := json.Marshal(fleets[55].List)
	if !reflect.DeepEqual(stored, restored) || Get(c, Key(13005, 171001)) != 45 {
		t.Fatal("stash changed cargo or invented refund")
	}
	if _, err = e.SeaUnion(w, u, d, nil, "refreshUnionShip", gameconfig.Row{"uuid": uuid}); !IsRefusal(err) {
		t.Fatal("member refreshed captain cargo")
	}
}

func TestSeaUnionRefreshMySQLConcurrentSpendRollback(t *testing.T) {
	e, w, u, c, _ := seaUnionFixture(t)
	suffix := fmt.Sprintf("-refresh-%d", time.Now().UnixNano())
	oldID := c.ID
	for _, r := range []*storage.Role{w, u, c} {
		r.Account += suffix
		r.ID += time.Now().UnixNano() % 1000000000000
	}
	registry, _ := ReadUnions(u)
	g := registry.Guilds[55]
	v := g.Members[oldID]
	delete(g.Members, oldID)
	v.ID = c.ID
	v.Account = c.Account
	g.Members[c.ID] = v
	g.Leader = c.ID
	if err := writePrivate(u, "unions", registry); err != nil {
		t.Fatal(err)
	}
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	c.Set(Key(13005, 171001), 15)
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
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, c} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	call := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
			_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[c.Account], nil, "refreshUnionShip", gameconfig.Row{"uuid": uuid})
			if err != nil {
				return err
			}
			if abort {
				return errors.New("refresh commit failure")
			}
			return nil
		})
		return err
	}
	if err = call(a, true); err == nil || IsRefusal(err) {
		t.Fatal("refresh failed before rollback", err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- call(s, false) }()
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		if err != nil && !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(c.Account, nil)
	if err != nil || Get(r, Key(13005, 171001)) != 0 {
		t.Fatal("concurrent fee mismatch", err)
	}
	world, err := reopened.LoadOrCreate(w.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](world, seaUnionKey)
	if fleets[55].RefreshCount != 3 {
		t.Fatal("refresh count did not match actual fees")
	}
}
