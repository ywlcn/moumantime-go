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

func TestSixCampPeakPreTeamConcurrentReopen(t *testing.T) {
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
	member := acc + "-member"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	makers[member] = func() *storage.Role { return &storage.Role{Account: member, ID: 2003, Attributes: map[string]any{}} }
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		r.Set(Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(Key(13005, 110193), 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}, 2003: {ID: 2003, Account: member}}}}}); er != nil {
			return er
		}
		_, er := e.SixCampPeakMapCommand(rs[world], r, nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
		if er != nil {
			return er
		}
		rs[member].Set(Key(2004, 1034), true)
		_, er = e.SixCampPeakMapCommand(rs[world], rs[member], nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}

	var home int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		home, er = e.sixCampPeakHome(m.Camp)
		if er != nil {
			return er
		}
		m.Troops[1] = &SixCampPeakTroop{Tid: 101, Count: 3, Max: 3, Home: home}
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(st *storage.Store, quit, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], rs); er != nil {
				return er
			}
			_, er := e.SixCampPeakSetPre(rs[world], rs[acc], gameconfig.Row{"activityId": 815, "soldierType": 1, "quit": quit})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return e.SixCampPeakBattleClock(rs[world], rs)
		})
		return er
	}
	if er := run(a, false, true); er == nil {
		t.Fatal("rollback missing")
	}
	r, err := b.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	m, err := e.sixCampPeakMilitary(r)
	if err != nil || m.Troops[1].PreTeam {
		t.Fatal("rollback leaked", err)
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
			if er := run(st, false, false); er == nil {
				wins.Add(1)
			} else {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 12 {
		t.Fatal("idempotent queue", wins.Load())
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	m, err = e.sixCampPeakMilitary(r)
	if err != nil || !m.Troops[1].PreTeam || m.Troops[1].Count != 3 || m.Merit != 0 {
		t.Fatal("reopen queue state", m, err)
	}
	worldRole, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.sixCampPeakMap(worldRole)
	if err != nil || !v.Marches[sixCampMarchKey(r.ID, 1)].Info.PreTeam {
		t.Fatal("path flag", err)
	}
	if er := run(c, true, false); er != nil {
		t.Fatal(er)
	}
	if er := run(c, true, false); er != nil {
		t.Fatal("idempotent cancel", er)
	}
}

func TestSixCampPeakPreTeamPriorityBattle(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	home, err := e.sixCampPeakHome(101)
	if err != nil {
		t.Fatal(err)
	}
	for _, pre := range []bool{false, true} {
		defender := &SixCampPeakMilitary{Period: start, Camp: 101, Union: 7, Troops: map[int64]*SixCampPeakTroop{1: {Tid: 101, Count: 3, Max: 3, Home: home}, 2: {Tid: 201, Count: 3, Max: 3, Home: home, PreTeam: pre}}, TileCamps: map[int64]int64{}}
		attacker := &SixCampPeakMilitary{Period: start, Camp: 102, Union: 8, Troops: map[int64]*SixCampPeakTroop{1: {Tid: 101, Count: 2, Max: 2, Home: home}}, TileCamps: map[int64]int64{}}
		v := &SixCampPeakMapState{Period: start, Entered: map[int64]SixCampPeakEntry{}, Tiles: map[int64]*SixCampTileState{home: {Tile: home, Camp: 101, WallHP: 100}}, Marches: map[string]*SixCampMarch{}, Battles: map[int64]*SixCampBattleRecord{}}
		shared := &storage.Role{ID: 99, Account: "world", Attributes: map[string]any{}}
		u := &UnionRegistry{Guilds: map[int64]*UnionData{7: {ID: 7}, 8: {ID: 8}}}
		if er := writePrivate(shared, "six-camp-peak:world", &SixCampPeakWorld{Period: start, FrozenAt: start + 86400, Candidates: []SixCampPeakUnion{{UnionID: 7, Members: []int64{1}}, {UnionID: 8, Members: []int64{2}}}}); er != nil {
			t.Fatal(er)
		}
		if er := e.sixCampPeakResolve(shared, v, map[int64]*SixCampPeakMilitary{1: defender, 2: attacker}, u, 2, 1, v.Tiles[home], now.UnixMilli()); er != nil {
			t.Fatal(er)
		}
		first, second := int64(1), int64(3)
		if pre {
			first, second = 3, 1
		}
		if defender.Troops[1].Count != first || defender.Troops[2].Count != second {
			t.Fatal("priority did not change real attrition", pre, defender.Troops)
		}
		defender.Troops[2].Moving = true
		e.sixCampPeakSyncPreTeams(v, map[int64]*SixCampPeakMilitary{1: defender})
		if defender.Troops[2].PreTeam {
			t.Fatal("moving priority retained")
		}
	}
}
