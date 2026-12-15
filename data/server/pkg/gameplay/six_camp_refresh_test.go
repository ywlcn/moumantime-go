package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSixCampRefreshPingAndLostSoldierSnapshot(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	acc := fmt.Sprintf("six-camp-refresh-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}}}); er != nil {
			return er
		}
		_, er := e.SixCampBase(rs[world], r, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, args gameconfig.Row, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampMilitary(rs[world], rs[acc], op, args)
			if er == nil && abort {
				return errors.New("abort")
			}
			return er
		})
		return er
	}
	args := gameconfig.Row{"activityId": 812}
	summon := gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(10)}}}
	if er := call(a, "syncPower", args, false); er != nil {
		t.Fatal(er)
	}
	if er := call(a, "syncPower", args, false); !IsRefusal(er) {
		t.Fatal("cooldown missing", er)
	}
	if er := call(a, "summon", summon, false); !IsRefusal(er) {
		t.Fatal("zero initial reserves accepted", er)
	}
	now = now.Add(10 * time.Minute)
	var pingWG sync.WaitGroup
	for i := 0; i < 12; i++ {
		pingWG.Add(1)
		go func(i int) {
			defer pingWG.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, er := e.SixCampBase(rs[world], rs[acc], "ping", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
				return er
			})
			if er != nil {
				t.Error(er)
			}
		}(i)
	}
	pingWG.Wait()
	pingSaved, er := b.LoadOrCreate(acc, makers[acc])
	if er != nil || Get(pingSaved, 21147) != 10 {
		t.Fatal("concurrent ping accrued incorrectly", er)
	}
	if er := call(a, "summon", summon, true); er == nil {
		t.Fatal("forced rollback missing")
	}
	r, err := b.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 0 {
		t.Fatal("rolled back troop leaked", err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := call(s, "summon", summon, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("reserve double spend", wins.Load())
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 10 || Get(r, 21147) != 0 || Get(r, Key(23147, 1)) != 100 {
		t.Fatal("military persistence", err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[acc].Set(Key(44147, 1), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 10 || e.Config.Get("SixCampTile", Get(r, Key(44147, 1))) == nil {
		t.Fatal("legacy enter did not repair home or changed soldiers", err)
	}
	keptHome := Get(r, Key(44147, 1))
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(44147, 1)) != keptHome {
		t.Fatal("valid home overwritten", err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_MILITARY_FIXTURE"); p != "" {
		dt, er := r.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"attributes": dt, "summon": summon}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[acc].Set(Key(2021, 1), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if er := call(c, "syncPower", args, false); !IsRefusal(er) {
		t.Fatal("removed active troop type was discarded", er)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[acc].Set(Key(19147, 1), 0)
		rs[acc].Set(21147, 50)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := call(c, "syncPower", args, false); er != nil {
		t.Fatal(er)
	}
	cleared, er := c.LoadOrCreate(acc, makers[acc])
	if er != nil || Get(cleared, Key(20147, 1)) != 0 || Get(cleared, Key(23147, 1)) != 0 || Get(cleared, 25147) != 0 {
		t.Fatal("stale soldier snapshot", er)
	}
	now = now.Add(time.Minute)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampBase(rs[world], rs[acc], "ping", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	kept, er := c.LoadOrCreate(acc, makers[acc])
	if er != nil || Get(kept, 21147) != 50 {
		t.Fatal("capacity reduction destroyed reserves", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := call(c, "summon", summon, false); !IsRefusal(er) {
		t.Fatal("old period entry accepted", er)
	}
}
