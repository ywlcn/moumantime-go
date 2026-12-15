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

func TestSixCampPeakNativeCityConcurrentReopen(t *testing.T) {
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
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		v.Tiles[target] = &SixCampTileState{Tile: target, Camp: 102, WallHP: 2, NPCs: []SixCampNPCUnit{}}
		for _, acc := range []string{atk, def} {
			m, er := e.sixCampPeakMilitary(rs[acc])
			if er != nil {
				return er
			}
			count, home := int64(20), origin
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

	project := func(st *storage.Store, abort bool) error {
		_, er := st.Transaction(atk, makers[atk], func(r *storage.Role) error {
			before := string(r.Data["six-camp-peak:military"])
			dt, er := e.SixCampPeakAttributes(r)
			if er != nil {
				return er
			}
			for _, kind := range cfg.Tables["SoldierType"] {
				k := kind.N("tid")
				tile := int64(0)
				for i := 0; i < len(dt); i += 2 {
					if fmt.Sprint(dt[i]) == fmt.Sprint(Key(44147, k)) {
						tile = gameconfig.Number(dt[i+1])
					}
				}
				row := cfg.Get("SixCampTile", tile)
				if row == nil || row.N("mapType") != 2 {
					return fmt.Errorf("invalid home %d", tile)
				}
				if k != 1 && row.N("city") != cfg.Get("SixCampType", 101).N("city") {
					return errors.New("unowned home mismatch")
				}
			}
			if before != string(r.Data["six-camp-peak:military"]) {
				return errors.New("projection mutated army")
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	if project(a, true) == nil {
		t.Fatal("rollback absent")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := project(st, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	if er := project(c, false); er != nil {
		t.Fatal(er)
	}
	r, _ := c.LoadOrCreate(atk, makers[atk])
	m, _ := e.sixCampPeakMilitary(r)
	if len(m.Troops) != 1 || m.Troops[1].Home != origin || m.Troops[1].Count != 20 || Get(r, Key(19147, 1)) != 777 {
		t.Fatal("existing path or ordinary state changed", m)
	}
}
