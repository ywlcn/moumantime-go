package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSixCampPeakAutomaticConcurrentReopen(t *testing.T) {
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
	acc := fmt.Sprintf("six-camp-peak-entry-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		r.Set(Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(Key(13005, 110193), 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}}}); er != nil {
			return er
		}
		_, er := e.SixCampPeakMapCommand(rs[world], r, nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, args gameconfig.Row, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			fingerprint := func() string {
				v := map[string]any{}
				for k, value := range rs[acc].Attributes {
					n, _ := strconv.ParseInt(k, 10, 64)
					if n%1000 == 147 {
						v[k] = value
					}
				}
				for _, r := range []*storage.Role{rs[acc], rs[world]} {
					for k, value := range r.Data {
						if strings.HasPrefix(k, "six-camp:") {
							v[r.Account+":"+k] = value
						}
					}
				}
				raw, _ := json.Marshal(v)
				return string(raw)
			}
			before := fingerprint()
			_, er := e.SixCampPeakMapCommand(rs[world], rs[acc], nil, op, args)
			if before != fingerprint() {
				return errors.New("peak mutated normal military state")
			}
			if er == nil && abort {
				return errors.New("abort")
			}
			return er
		})
		return er
	}

	auto := func(st *storage.Store, enabled bool, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampPeakAutomatic(rs[world], rs[acc], "setAutoSummon", gameconfig.Row{"activityId": 815, "soldierType": 1, "auto": enabled})
			if er == nil && abort {
				return errors.New("rollback")
			}
			return er
		})
		return er
	}
	args := gameconfig.Row{"activityId": 815}
	if er := call(a, "syncPower", args, false); er != nil {
		t.Fatal(er)
	}
	now = now.Add(10 * time.Minute)
	if er := auto(a, true, true); er == nil {
		t.Fatal("rollback absent")
	}
	r, _ := b.LoadOrCreate(acc, makers[acc])
	mil, _ := e.sixCampPeakMilitary(r)
	if mil.Troops[1].AutoSummon || mil.Troops[1].Count != 0 || mil.Reserve != 0 {
		t.Fatal("rollback leaked")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := auto(st, true, false); er != nil {
				t.Error(er)
			} else {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 12 {
		t.Fatal("idempotent toggles", wins.Load())
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if !mil.Troops[1].AutoSummon || mil.Troops[1].Count != 10 || mil.Reserve != 0 || Get(r, 21147) != 888 || Get(r, Key(19147, 1)) != 777 {
		t.Fatal("reopen or duplicate reserve spend", mil)
	}
	now = now.Add(2 * time.Minute)
	if er := call(c, "ping", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].Count != 12 || mil.Reserve != 0 {
		t.Fatal("natural refill", mil)
	}
	if er := auto(c, false, false); er != nil {
		t.Fatal(er)
	}
	now = now.Add(time.Minute)
	if er := call(c, "ping", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].AutoSummon || mil.Troops[1].Count != 12 || mil.Reserve != 1 {
		t.Fatal("disabled still consumed", mil)
	}
	// Occupied-home boundary fixture: enable refuses, false cancels safely.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		home, _ := e.sixCampPeakHome(mil.Camp)
		home, _ = e.sixCampPeakCanonicalTile(home)
		v.Tiles[home] = &SixCampTileState{Tile: home, Camp: 102}
		return writePrivate(rs[world], "six-camp-peak:map", v)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := auto(c, true, false); !IsRefusal(er) {
		t.Fatal("occupied home accepted", er)
	}
	if er := auto(c, false, false); er != nil {
		t.Fatal("occupied home cannot disable", er)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakAutomatic(rs[world], rs[acc], "setAutoMove", gameconfig.Row{"activityId": 815, "soldierType": 1, "auto": false})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	// Removed current guild membership cannot spend or change private settings.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[3001].Members, 2001)
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := auto(c, false, false); !IsRefusal(er) {
		t.Fatal("departed actor accepted", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := auto(c, true, false); !IsRefusal(er) {
		t.Fatal("old entry accepted", er)
	}
}

func TestSixCampPeakAutomaticOfflineEqualsPolling(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	home, err := e.sixCampPeakHome(101)
	if err != nil {
		t.Fatal(err)
	}
	canonical, _ := e.sixCampPeakCanonicalTile(home)
	actor := &storage.Role{Attributes: map[string]any{}}
	actor.Set(Key(2021, 1), 101)
	makeState := func() *SixCampPeakMilitary {
		return &SixCampPeakMilitary{Period: 100000, Last: 100000, Camp: 101, Capacity: 1000, Troops: map[int64]*SixCampPeakTroop{1: {Tid: 101, Max: 100, Home: home, AutoSummon: true}}, TileCamps: map[int64]int64{canonical: 101}}
	}
	a, b := makeState(), makeState()
	v := &SixCampPeakMapState{}
	if err = e.sixCampPeakAutoTick(v, a, actor, 100000+20*3600); err != nil {
		t.Fatal(err)
	}
	for at := int64(100060); at <= 100000+20*3600; at += 60 {
		if err = e.sixCampPeakAutoTick(v, b, actor, at); err != nil {
			t.Fatal(err)
		}
	}
	if a.Reserve != b.Reserve || a.Troops[1].Count != b.Troops[1].Count || a.Reserve != 1000 || a.Troops[1].Count != 100 {
		t.Fatal("offline production mismatch", a, b)
	}
	// Moving units cannot consume reserves, and foreign occupation pauses it.
	c := makeState()
	c.Troops[1].Moving = true
	if err = e.sixCampPeakAutoTick(v, c, actor, 100600); err != nil {
		t.Fatal(err)
	}
	if c.Reserve != 10 || c.Troops[1].Count != 0 {
		t.Fatal("moving consumed")
	}
	c.Troops[1].Moving = false
	v.Tiles = map[int64]*SixCampTileState{canonical: {Camp: 102}}
	if err = e.sixCampPeakAutoTick(v, c, actor, 100660); err != nil {
		t.Fatal(err)
	}
	if c.Reserve != 11 || c.Troops[1].Count != 0 {
		t.Fatal("occupied consumed")
	}
}
