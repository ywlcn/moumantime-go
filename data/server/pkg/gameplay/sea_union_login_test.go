package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaUnionLoginMySQLConcurrentClaim(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	suffix := fmt.Sprintf("-voyage-%d", time.Now().UnixNano())
	for _, r := range []*storage.Role{w, u, c, d} {
		r.Account += suffix
	}
	registry, _ := ReadUnions(u)
	g := registry.Guilds[55]
	for _, r := range []*storage.Role{c, d} {
		v := g.Members[r.ID]
		delete(g.Members, r.ID)
		r.ID += time.Now().UnixNano() % 1000000000000
		v.ID = r.ID
		v.Account = r.Account
		g.Members[r.ID] = v
	}
	g.Leader = c.ID
	w.ID += time.Now().UnixNano() % 1000000000000
	u.ID += time.Now().UnixNano() % 1000000000000
	if err := writePrivate(u, "unions", registry); err != nil {
		t.Fatal(err)
	}
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 0}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Hour)
	if _, err = e.SeaUnionLogin(w, u, c); err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	share := fleets[55].Shares[d.ID]
	before := map[int64]int64{}
	for _, key := range share.IDs {
		before[key] = Get(d, key)
	}
	projection, err := e.SeaUnionLogin(w, u, d)
	if err != nil || projection["claimableSlotId"] != int64(2) {
		t.Fatal("login lost claim", err)
	}
	delete(registry.Guilds, 55)
	if err = writePrivate(u, "unions", registry); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, c, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2}); !IsRefusal(err) {
		t.Fatal("departure ownership bypass", err)
	}
	if projection, err := e.SeaUnionLogin(w, u, d); err != nil || projection != nil {
		t.Fatal("guildless login failed", projection, err)
	}
	config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if config != "" {
			s, err = storage.OpenConfig(config)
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
	if config != "" {
		b = open()
		defer b.Close()
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, d} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	var wg sync.WaitGroup
	_, abortErr := a.TransactionMany(inits, func(roles map[string]*storage.Role) error {
		_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[d.Account], nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
		if err != nil {
			return err
		}
		return errors.New("injected cargo commit failure")
	})
	if abortErr == nil || IsRefusal(abortErr) {
		t.Fatal("cargo did not reach rollback", abortErr)
	}
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
				_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[d.Account], nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
				return err
			})
			ch <- err
		}()
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		if err != nil {
			t.Fatal(err)
		}
	}
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(d.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, key := range share.IDs {
		if Get(r, key)-before[key] != share.Counts[i] {
			t.Fatal("concurrent overclaim", key)
		}
	}
}
