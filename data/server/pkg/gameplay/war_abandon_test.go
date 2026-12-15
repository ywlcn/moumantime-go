package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWarAbandonOwnershipProductionAtomic(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC).Unix())
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(clock.Load(), 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	prefix := fmt.Sprintf("war-home-%d", time.Now().UnixNano())
	world, actor := prefix+"world", prefix+"a"
	makers := map[string]func() *storage.Role{}
	for i, acc := range []string{world, actor, prefix + "b", prefix + "c", prefix + "d", prefix + "e"} {
		makers[acc] = func() *storage.Role {
			return &storage.Role{ID: int64(i+1) + time.Now().UnixNano()%1000000000000, Account: acc, Attributes: map[string]any{}}
		}
	}
	cities := []int64{}
	for _, c := range cfg.Tables["WarCity"] {
		if c.N("map") == 2 {
			cities = append(cities, c.N("tid"))
		}
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i] < cities[j] })
	home, target := cities[0], cities[1]
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Level: 5, Leader: rs[actor].ID, Members: map[int64]UnionMember{}}}}
		for acc, r := range rs {
			if acc == world {
				continue
			}
			u.Guilds[1].Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
			r.Set(Key(2004, 5006), true)
			r.Set(71041, 2)
			r.Set(62041, 1)
			r.Set(63041, 1)
			r.Set(16042, 12)
			r.Set(21041, home)
			r.Set(25041, home)
			r.Set(1052, 1)
		}
		// Isolated ownership fixture tests movement, not a claimed battle victory.
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		if er := writePrivate(rs[world], "war:territory", &WarTerritory{Cities: map[int64]*WarCityBattle{target: {City: target, Round: 1, Owner: 1, NPC: map[int64]int64{}}}}); er != nil {
			return er
		}
		rs[actor].Set(Key(89041, 1), 8)
		if er := writePrivate(rs[actor], "war:movement", map[int64]*WarMovement{1: {Kind: 1, State: 8, Start: home, Target: home, UnionID: 1, Round: 1}}); er != nil {
			return er
		}
		return e.Grant(rs[actor], NewAward(), 101000, 5000)
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		g := u.Guilds[1]
		member := g.Members[rs[actor].ID]
		member.Job = 1
		g.Members[member.ID] = member
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		_, er = e.WarCommandCommand(rs[world], rs[actor], rs, "appointCommander", gameconfig.Row{"roleId": rs[actor].ID, "up": true})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}

	mutate := func(fn func(map[string]*storage.Role) error) error { _, er := a.TransactionMany(makers, fn); return er }
	invoke := func() error {
		return mutate(func(rs map[string]*storage.Role) error {
			_, er := e.WarDeleteCity(rs[world], rs[actor], rs, target)
			return er
		})
	}
	if err = mutate(func(rs map[string]*storage.Role) error {
		for acc, r := range rs {
			if acc != world {
				r.Set(39041, e.Sec()+86400)
				if er := e.WarCityProductionSync(rs[world], r, nil); er != nil {
					return er
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	clock.Add(120)
	// Friday19:00 UTC+8 is an actual fighting window; it refuses abandonment.
	initial := clock.Load()
	clock.Store(time.Date(2026, 10, 23, 11, 0, 0, 0, time.UTC).Unix())
	if err = invoke(); !IsRefusal(err) {
		t.Fatal("fighting window allowed", err)
	}
	clock.Store(initial)
	if err = mutate(func(rs map[string]*storage.Role) error { rs[actor].Set(22041, target); return nil }); err != nil {
		t.Fatal(err)
	}
	if err = invoke(); !IsRefusal(err) {
		t.Fatal("incoming resident allowed")
	}
	_ = mutate(func(rs map[string]*storage.Role) error { rs[actor].Set(22041, 0); return nil })
	rollback := fmt.Errorf("rollback")
	err = mutate(func(rs map[string]*storage.Role) error {
		if _, er := e.WarDeleteCity(rs[world], rs[actor], rs, target); er != nil {
			return er
		}
		return rollback
	})
	if err != rollback {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var successes atomic.Int64
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			er := invoke()
			if er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("duplicate abandonment", successes.Load())
	}
	saved, _ := a.LoadOrCreate(world, makers[world])
	w, err := readWarTerritory(saved)
	if err != nil || w.Cities[target].Owner != 0 || len(w.Cities[target].Ownership) != 2 {
		t.Fatal("lost ownership history", err)
	}
	r, _ := a.LoadOrCreate(actor, makers[actor])
	p, err := readPrivate[map[int64]*WarCityProduction](r, "war:city-production")
	if err != nil || p[target] == nil || p[target].Active || p[target].Pending != 2*p[target].Rate {
		t.Fatal("production not closed exactly", p[target], err)
	}
	pending := p[target].Pending
	clock.Add(600)
	if err = mutate(func(rs map[string]*storage.Role) error { return e.WarCityProductionSync(rs[world], rs[actor], nil) }); err != nil {
		t.Fatal(err)
	}
	r, _ = a.LoadOrCreate(actor, makers[actor])
	p, _ = readPrivate[map[int64]*WarCityProduction](r, "war:city-production")
	if p[target].Pending != pending {
		t.Fatal("production after abandonment")
	}
}
