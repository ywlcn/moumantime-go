package gameplay

import (
	"encoding/json"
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

func TestWarHomeAtomicMoveFinishAndCancel(t *testing.T) {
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
		if c.N("map") == 1 {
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
			r.Set(71041, 1)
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
	call := func(s *storage.Store, op string, args gameconfig.Row) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.WarHome(rs[world], rs[actor], rs, op, args)
			return er
		})
		return out, er
	}
	if _, err = call(a, "moveHome", gameconfig.Row{"tid": target}); err != nil {
		t.Fatal(err)
	}
	r, err := a.LoadOrCreate(actor, makers[actor])
	if err != nil || Get(r, 21041) != home || Get(r, 23041) != e.Sec()+1800 {
		t.Fatal("travel bypass", err)
	}
	var wg sync.WaitGroup
	var successes atomic.Int64
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := call(s, "moveHomeFinish", nil)
			if er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(actor, makers[actor])
	if err != nil || successes.Load() != 1 || Get(r, 21041) != target || Get(r, Key(13005, 101000)) != 2000 || Get(r, 23041) != 0 {
		t.Fatal("duplicate charge or wrong home", successes.Load(), err)
	}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil || moves[1].Target != target {
		t.Fatal("home defender stayed in old city", err)
	}
	if _, err = call(c, "moveHome", gameconfig.Row{"tid": home}); err != nil {
		t.Fatal(err)
	}
	before, _ := c.LoadOrCreate(actor, makers[actor])
	encoded, _ := json.Marshal(before)
	if _, err = call(c, "moveHomeFinish", nil); !IsRefusal(err) {
		t.Fatal("insufficient paid shortcut accepted")
	}
	after, _ := c.LoadOrCreate(actor, makers[actor])
	encoded2, _ := json.Marshal(after)
	if string(encoded) != string(encoded2) {
		t.Fatal("failed paid shortcut mutated role")
	}
	if _, err = call(c, "cancelMoveHome", nil); err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(actor, makers[actor])
	if Get(r, 24041) != 1 || Get(r, 23041) != e.Sec()+5 {
		t.Fatal("missing return travel")
	}
	clock.Add(5)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarHomeSync(rs[world], rs) })
	if err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(actor, makers[actor])
	if Get(r, 21041) != target || Get(r, 23041) != 0 {
		t.Fatal("cancel moved home")
	}
	if _, err = call(c, "moveHome", gameconfig.Row{"tid": home}); err != nil {
		t.Fatal(err)
	}
	clock.Add(1800)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarHomeSync(rs[world], rs) })
	if err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(actor, makers[actor])
	if Get(r, 21041) != home || Get(r, Key(13005, 101000)) != 2000 {
		t.Fatal("natural completion charged")
	}
	if _, err = call(c, "moveHome", gameconfig.Row{"tid": target}); err != nil {
		t.Fatal(err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w, er := readWarTerritory(rs[world])
		if er != nil {
			return er
		}
		w.Cities[target].Owner = 2
		return writePrivate(rs[world], "war:territory", w)
	})
	if err != nil {
		t.Fatal(err)
	}
	clock.Add(1800)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarHomeSync(rs[world], rs) })
	if err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(actor, makers[actor])
	if Get(r, 21041) != home || Get(r, 23041) != 0 {
		t.Fatal("moved into lost city")
	}
}
