package gameplay

import (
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

func TestSixCampPeakHuntAchievementConcurrentReopen(t *testing.T) {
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
	base := fmt.Sprintf("peak-battle-%d", time.Now().UnixNano())
	world, atk, def := base+"-world", base+"-a", base+"-b"
	makers := map[string]func() *storage.Role{}
	for i, acc := range []string{world, atk, def} {
		makers[acc] = func() *storage.Role {
			return &storage.Role{ID: int64(7000 + i), Account: acc, Attributes: map[string]any{}}
		}
	}
	var target, origin int64
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") == 2 && tile.N("city") != 0 {
			target = tile.N("tid")
			canonical, _ := e.sixCampPeakCanonicalTile(target)
			if canonical != target {
				continue
			}
			for _, n := range cfg.Tables["SixCampTile"] {
				if n.N("mapType") == 2 && sixCampNear(tile, n) {
					origin = n.N("tid")
					break
				}
			}
			if origin != 0 {
				break
			}
		}
	}
	if target == 0 || origin == 0 {
		t.Fatal("no adjacent peak tiles")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Leader: 7001, Members: map[int64]UnionMember{7001: {ID: 7001, Account: atk}}}, 2: {ID: 2, Leader: 7002, Members: map[int64]UnionMember{7002: {ID: 7002, Account: def}}}}}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, acc := range []string{atk, def} {
			r := rs[acc]
			r.Set(Key(2004, 1034), 1)
			r.Set(Key(2021, 1), 101)
			r.Set(Key(55099, 1), 90000)
			r.Set(Key(19147, 1), 777)
			if _, er := e.SixCampPeakMapCommand(rs[world], r, nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}); er != nil {
				return er
			}
		}
		for _, acc := range []string{atk, def} {
			if _, er := e.SixCampPeakMapCommand(rs[world], rs[acc], nil, "syncPower", gameconfig.Row{"activityId": 815}); er != nil {
				return er
			}
		}
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		v.Tiles[target] = &SixCampTileState{Tile: target, Camp: 102, WallHP: 100, NPCs: []SixCampNPCUnit{}}
		for _, acc := range []string{atk, def} {
			m, er := e.sixCampPeakMilitary(rs[acc])
			if er != nil {
				return er
			}
			count, home := int64(200), origin
			if acc == def {
				count, home = 10, target
			}
			m.Troops[1] = &SixCampPeakTroop{Tid: 101, Count: count, Max: 300, Home: home, Moving: acc == atk}
			if er = writePrivate(rs[acc], "six-camp-peak:military", m); er != nil {
				return er
			}
		}
		// Saved in-flight march and defending army fixture: resolve through actual clock, never force win.
		v.Marches[sixCampMarchKey(7001, 1)] = &SixCampMarch{Account: atk, UnionID: 1, Period: v.Period, Group: 1, Info: SixCampPathInfo{PlayerID: 7001, SoldierType: 1, CurTile: origin, StartMs: now.UnixMilli() - 2000, ArriveMs: now.UnixMilli() - 1000, PathList: []int64{origin, target}}}
		return writePrivate(rs[world], "six-camp-peak:map", v)
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.SixCampPeakBattleClock(rs[world], map[string]*storage.Role{atk: rs[atk], def: rs[def]}); er != nil {
			return er
		}
		m, er := e.sixCampPeakMilitary(rs[atk])
		if er != nil {
			return er
		}
		if m.Merit != 110 {
			return fmt.Errorf("actual merit %d", m.Merit)
		}
		m.Reserve = 1
		return writePrivate(rs[atk], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	period, _, _ := e.activityPeriod()
	now = time.Unix(period+145*3600, 0)
	_, err = a.Transaction(atk, makers[atk], func(r *storage.Role) error {
		m, er := e.sixCampPeakMilitary(r)
		if er != nil {
			return er
		}
		m.Last = now.Unix()
		return writePrivate(r, "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			out, er := e.SixCampPeakHuntScore(rs[world], rs[atk], gameconfig.Row{"activityId": 815, "count": 1})
			if er != nil {
				return er
			}
			if out.(map[string]any)["gainScore"] != int64(10) {
				return errors.New("gain mismatch")
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	if run(a, true) == nil {
		t.Fatal("rollback missing")
	}
	r, _ := b.LoadOrCreate(atk, makers[atk])
	m, _ := e.sixCampPeakMilitary(r)
	h, _ := e.sixCampPeakHuntState(r)
	if m.Reserve != 1 || m.Merit != 110 || h.Used != 0 || h.Earned != 110 {
		t.Fatal("rollback leaked", m, h)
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
			er := run(st, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate hunt", wins.Load())
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(atk, makers[atk])
	m, _ = e.sixCampPeakMilitary(r)
	h, _ = e.sixCampPeakHuntState(r)
	if m.Reserve != 0 || m.Merit != 110 || h.Used != 1 || h.Earned != 120 || Get(r, Key(13005, 139002)) != 120 || Get(r, Key(19147, 1)) != 777 {
		t.Fatal("reopen or ranking isolation", m, h)
	}
	claim := func(st *storage.Store, abort bool) error {
		_, er := st.Transaction(atk, makers[atk], func(r *storage.Role) error {
			_, er := e.ActivityClaim(r, 815, []int64{12801, 12802})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("claim rollback")
			}
			return nil
		})
		return er
	}
	if claim(a, true) == nil {
		t.Fatal("claim rollback absent")
	}
	wins.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := claim(st, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate claim")
	}
	r, _ = c.LoadOrCreate(atk, makers[atk])
	if Get(r, Key(13005, 101000)) != 3 {
		t.Fatal("claim total")
	}
	h, _ = e.sixCampPeakHuntState(r)
	if !h.Claimed[12801] || !h.Claimed[12802] {
		t.Fatal("claim receipts")
	}
	// Final reward phase still accepts unused earned quota; all map battle clocks remain closed.
	// Remain in the final reward phase.
	if now.Unix() < h.Period+144*3600 {
		t.Fatal("fixture phase")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[def])
		if er != nil {
			return er
		}
		m.Reserve = 1
		if er = writePrivate(rs[def], "six-camp-peak:military", m); er != nil {
			return er
		}
		_, er = e.SixCampPeakHuntScore(rs[world], rs[def], gameconfig.Row{"activityId": 815, "count": 1})
		if !IsRefusal(er) {
			return errors.New("unearned quota accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(h.Period+168*3600, 0)
	if er := run(a, false); !IsRefusal(er) {
		t.Fatal("week stale hunt")
	}
	r, _ = c.LoadOrCreate(atk, makers[atk])
	h, _ = e.sixCampPeakHuntState(r)
	if h.Earned != 0 || h.Used != 0 || len(h.Claimed) != 0 {
		t.Fatal("week reset", h)
	}
}
