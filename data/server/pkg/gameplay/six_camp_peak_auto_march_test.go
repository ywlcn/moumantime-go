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

func TestSixCampPeakAutoMarchConcurrentReopen(t *testing.T) {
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

	now = now.Add(10 * time.Minute)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakMapCommand(rs[world], rs[acc], nil, "syncPower", gameconfig.Row{"activityId": 815})
		if er != nil {
			return er
		}
		_, er = e.SixCampPeakAutomatic(rs[world], rs[acc], "setAutoMove", gameconfig.Row{"activityId": 815, "soldierType": 1, "auto": true})
		if !IsRefusal(er) {
			return errors.New("empty target not refused")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Explicit map fixture defines an actual prior manual destination; transaction tests
	// exercise authority/storage, while WS below supplies real manual/return requests.
	var target int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		t := m.Troops[1]
		home := cfg.Get("SixCampTile", t.Home)
		for _, r := range cfg.Tables["SixCampTile"] {
			if r.N("mapType") == 2 && r.N("city") == 0 && sixCampNear(home, r) {
				target = r.N("tid")
				break
			}
		}
		if target == 0 {
			return errors.New("no neighboring destination")
		}
		t.AutoTarget = target
		t.Count = t.Max
		m.Reserve = 10
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(st *storage.Store, enable, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampPeakAutomatic(rs[world], rs[acc], "setAutoMove", gameconfig.Row{"activityId": 815, "soldierType": 1, "auto": enable})
			if er != nil {
				return er
			}
			if er = e.SixCampPeakBattleClock(rs[world], map[string]*storage.Role{acc: rs[acc]}); er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	if er := run(a, true, true); er == nil {
		t.Fatal("rollback missing")
	}
	r, _ := b.LoadOrCreate(acc, makers[acc])
	mil, _ := e.sixCampPeakMilitary(r)
	if mil.Troops[1].Moving || mil.Troops[1].AutoMove {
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
			if er := run(st, true, false); er != nil {
				t.Error(er)
			} else {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 12 {
		t.Fatal("concurrency", wins.Load())
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	shared, _ := c.LoadOrCreate(world, makers[world])
	v, _ := e.sixCampPeakMap(shared)
	march := v.Marches[sixCampMarchKey(r.ID, 1)]
	if !mil.Troops[1].Moving || !mil.Troops[1].AutoMove || march == nil || len(march.Info.PathList) != 2 || march.Info.PathList[1] != target {
		t.Fatal("reopen actual path", mil, march)
	}
	if er := run(c, false, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].AutoMove || !mil.Troops[1].Moving {
		t.Fatal("cancel teleported march")
	}
	// Insufficient strength waits for actual natural production, rather than sending an empty army.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		tr := m.Troops[1]
		tr.Moving = false
		tr.Home, _ = e.sixCampPeakHome(m.Camp)
		tr.Count = 0
		tr.Max = 2
		tr.AutoMove = true
		tr.AutoSummon = true
		tr.AutoReadyMS = 0
		m.Reserve = 0
		m.Last = e.Sec()
		m.Remainder = 0
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		delete(v.Marches, sixCampMarchKey(rs[acc].ID, 1))
		if er = writePrivate(rs[world], "six-camp-peak:map", v); er != nil {
			return er
		}
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	tick := func() error {
		_, er := c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			return e.SixCampPeakBattleClock(rs[world], map[string]*storage.Role{acc: rs[acc]})
		})
		return er
	}
	now = now.Add(time.Minute)
	if er := tick(); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].Moving || mil.Troops[1].Count != 1 {
		t.Fatal("early departure", mil)
	}
	now = now.Add(time.Minute)
	if er := tick(); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if !mil.Troops[1].Moving || mil.Troops[1].Count != 2 {
		t.Fatal("full strength failed to depart", mil)
	}
	// Current home occupation blocks future departures and replenishment.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		tr := m.Troops[1]
		tr.Moving = false
		tr.Home, _ = e.sixCampPeakHome(m.Camp)
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		delete(v.Marches, sixCampMarchKey(rs[acc].ID, 1))
		home, _ := e.sixCampPeakCanonicalTile(tr.Home)
		v.Tiles[home] = &SixCampTileState{Tile: home, Camp: 102}
		if er = writePrivate(rs[world], "six-camp-peak:map", v); er != nil {
			return er
		}
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if er := tick(); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].Moving {
		t.Fatal("occupied home departure")
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := run(c, true, false); !IsRefusal(er) {
		t.Fatal("stale period accepted", er)
	}
	_ = call
}
