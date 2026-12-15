package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSixCampPeakReportsAtomicConcurrentReopen(t *testing.T) {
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
	resolve := func(s *storage.Store, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], map[string]*storage.Role{atk: rs[atk], def: rs[def]}); er != nil {
				return er
			}
			if abort {
				return errors.New("force battle rollback")
			}
			return nil
		})
		return er
	}
	if resolve(a, true) == nil {
		t.Fatal("rollback not triggered")
	}
	r, _ := b.LoadOrCreate(atk, makers[atk])
	mil, _ := e.sixCampPeakMilitary(r)
	if mil.Troops[1].Count != 20 || mil.Merit != 0 || Get(r, Key(13005, 139002)) != 0 {
		t.Fatal("rollback leaked troops")
	}
	w, _ := b.LoadOrCreate(world, makers[world])
	v, _ := e.sixCampPeakMap(w)
	if v.Tiles[target].Camp != 102 || len(v.Battles) != 0 || len(v.Reports.Personal) != 0 {
		t.Fatal("rollback leaked map")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := resolve(s, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(atk, makers[atk])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].Count != 8 || mil.Troops[1].Moving || Get(r, Key(19147, 1)) != 777 {
		t.Fatal("durable attacker or ordinary isolation", mil)
	}
	d, _ := c.LoadOrCreate(def, makers[def])
	dm, _ := e.sixCampPeakMilitary(d)
	home, _ := e.sixCampPeakHome(102)
	if dm.Troops[1].Count != 0 || dm.Troops[1].Home != home {
		t.Fatal("defender loss/repatriation", dm)
	}
	w, _ = c.LoadOrCreate(world, makers[world])
	v, _ = e.sixCampPeakMap(w)
	if v.Tiles[target].Camp != 101 || v.Battles[target].Round != 1 {
		t.Fatal("capture replayed", v.Battles)
	}
	if mil.Merit != 12 || dm.Merit != 10 || Get(r, Key(13005, 139002)) != 12 || Get(d, Key(13005, 139002)) != 10 || len(r.Data["six-camp:score"]) != 0 {
		t.Fatal("merit replay/isolation", mil.Merit, dm.Merit)
	}
	ordinary, er := e.sixCampScoreLedger(r)
	if er != nil || ordinary.Score != 0 {
		t.Fatal("peak merit adopted into ordinary rank", ordinary, er)
	}
	for _, role := range []*storage.Role{r, d} {
		for _, op := range []string{"getSelfReport", "getCityReport"} {
			out, er := e.SixCampPeakReports(w, role, op, gameconfig.Row{"activityId": 815})
			if er != nil {
				t.Fatal(er)
			}
			field := "reportList"
			if op == "getCityReport" {
				field = "cityReportList"
			}
			want := 1
			if role.ID == r.ID && op == "getSelfReport" {
				want = 2
			}
			if len(out.(map[string]any)[field].([]map[string]any)) != want {
				t.Fatal("missing actual role/union report", op, out)
			}
		}
	}
	if p := os.Getenv("SIX_PEAK_REPORT_CORE_FIXTURE"); p != "" {
		raw, _ := json.Marshal(map[string]any{"personal": v.Reports.Personal[7001], "defender": v.Reports.Personal[7002], "city": v.Reports.Cities[1], "cityDefender": v.Reports.Cities[2]})
		if er := os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	frame, er := e.SixCampPeakFight(w, r, gameconfig.Row{"activityId": 815, "tileTid": target})
	if er != nil {
		t.Fatal(er)
	}
	noHistory := int64(0)
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") == 2 && tile.N("city") == 0 {
			noHistory = tile.N("tid")
			break
		}
	}
	if _, er = e.SixCampPeakFight(w, r, gameconfig.Row{"activityId": 815, "tileTid": noHistory}); !IsRefusal(er) {
		t.Fatal("empty battle fabricated")
	}
	if p := os.Getenv("SHIGUANG_PEAK_BATTLE_FIXTURE"); p != "" {
		raw, _ := json.MarshalIndent(map[string]any{"fight": frame, "target": target}, "", "  ")
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	// Polling order must not override event order: higher player id arrives first.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		v.Tiles[target] = &SixCampTileState{Tile: target, NPCs: []SixCampNPCUnit{}}
		delete(v.Battles, target)
		for _, acc := range []string{atk, def} {
			m, er := e.sixCampPeakMilitary(rs[acc])
			if er != nil {
				return er
			}
			m.Troops[1].Count, m.Troops[1].Home, m.Troops[1].Moving = 7, origin, true
			at := now.UnixMilli() - 1000
			if acc == def {
				at -= 1000
			}
			v.Marches[sixCampMarchKey(rs[acc].ID, 1)] = &SixCampMarch{Account: acc, UnionID: m.Union, Period: v.Period, Group: 1, Info: SixCampPathInfo{PlayerID: rs[acc].ID, SoldierType: 1, CurTile: origin, ArriveMs: at, PathList: []int64{origin, target}}}
			if er = writePrivate(rs[acc], "six-camp-peak:military", m); er != nil {
				return er
			}
		}
		return writePrivate(rs[world], "six-camp-peak:map", v)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er = resolve(b, false); er != nil {
		t.Fatal(er)
	}
	w, _ = c.LoadOrCreate(world, makers[world])
	v, _ = e.sixCampPeakMap(w)
	if v.Battles[target].Round != 2 || v.Tiles[target].Camp != 102 {
		t.Fatal("arrival order changed outcome", v.Battles[target], v.Tiles[target])
	}
	for _, acc := range []string{atk, def} {
		r, _ := c.LoadOrCreate(acc, makers[acc])
		m, _ := e.sixCampPeakMilitary(r)
		if m.Troops[1].Count != 0 {
			t.Fatal("two arrival losses not durable", acc, m.Troops[1])
		}
	}
}
