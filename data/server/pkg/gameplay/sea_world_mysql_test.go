package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaWorldMySQLConcurrentRobbery(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	a, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	base := time.Now().UnixNano() % 1000000000000
	prefix := fmt.Sprintf("sea-world-%d", time.Now().UnixNano())
	owner := prefix + "-owner"
	scope := "\x00" + prefix
	initial := func(account string, id int64) func() *storage.Role {
		return func() *storage.Role { return &storage.Role{ID: id, Account: account, Attributes: map[string]any{}} }
	}
	setup := func(r *storage.Role) {
		r.Set(5001, 29)
		r.Set(1061, 1)
		r.Set(3061, now.Unix()-86400*30)
		r.Set(Key(2004, 6141), 1)
		r.Set(Key(1022, 102001), 1)
	}
	roles, err := a.TransactionMany(map[string]func() *storage.Role{owner: initial(owner, base), scope: initial(scope, 9000000000005)}, func(rs map[string]*storage.Role) error {
		r := rs[owner]
		setup(r)
		if er := e.SetSeaTeam(r, 5, []int64{501}, []int64{102001}); er != nil {
			return er
		}
		_, er := e.SeaWorld(rs[scope], r, "trade", gameconfig.Row{"slotId": 1, "teamType": 5})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := seaState(roles[owner])
	ship := s.Ships[1]
	original := map[int64]int64{}
	for i, id := range ship.AwardData.IDs {
		original[id] = ship.AwardData.Counts[i]
	}
	accounts := []string{prefix + "-a", prefix + "-b", prefix + "-c"}
	for i, account := range accounts {
		_, err = a.Transaction(account, initial(account, base+int64(i)+1), func(r *storage.Role) error {
			setup(r)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(10022, 102001), 1000000000)
			r.Set(Key(11022, 102001), 1000000000)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 3)
	for i, account := range accounts {
		store := a
		if i%2 == 1 {
			store = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := store.TransactionMany(map[string]func() *storage.Role{owner: initial(owner, base), scope: initial(scope, 9000000000005), account: initial(account, base+int64(i)+1)}, func(rs map[string]*storage.Role) error {
				_, er := e.SeaFight(rs[scope], rs[account], rs[owner], gameconfig.Row{"uuid": ship.UUID, "teamType": 5})
				return er
			})
			results <- er
		}()
	}
	wg.Wait()
	close(results)
	ok, denied := 0, 0
	for er := range results {
		if er == nil {
			ok++
		} else if IsRefusal(er) {
			denied++
		} else {
			t.Fatal(er)
		}
	}
	if ok != 2 || denied != 1 {
		t.Fatalf("robbery limit race %d/%d", ok, denied)
	}
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r, err := c.LoadOrCreate(owner, initial(owner, base))
	if err != nil {
		t.Fatal(err)
	}
	s, _ = seaState(r)
	if len(s.Battles) != 2 || s.Ships[1].BattleNum != 2 {
		t.Fatal("lost battle history")
	}
	for i, id := range s.Ships[1].AwardData.IDs {
		total := s.Ships[1].AwardData.Counts[i]
		for j, account := range accounts {
			att, er := c.LoadOrCreate(account, initial(account, base+int64(j)+1))
			if er != nil {
				t.Fatal(er)
			}
			total += Get(att, id)
		}
		if total != original[id] {
			t.Fatalf("cargo not conserved %d: %d/%d", id, total, original[id])
		}
	}
	dir, err := c.LoadOrCreate(scope, initial(scope, 9000000000005))
	if err != nil {
		t.Fatal(err)
	}
	index, err := readPrivate[map[string]*SeaMatch](dir, "sea:active")
	if err != nil || index[ship.UUID].BattleNum != 2 {
		t.Fatal("directory not atomic", err)
	}
}
