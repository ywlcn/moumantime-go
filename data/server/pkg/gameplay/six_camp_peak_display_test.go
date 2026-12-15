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

func TestSixCampPeakDisplayAtomicConcurrentReopen(t *testing.T) {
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
	acc := fmt.Sprintf("six-camp-peak-display-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		r.Set(Key(13005, 101000), 1)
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
			var er error
			if op == "move" || op == "speedUp" {
				_, er = e.SixCampPeakMove(rs[world], rs[acc], op, args)
			} else {
				_, er = e.SixCampPeakMapCommand(rs[world], rs[acc], nil, op, args)
			}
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
	args := gameconfig.Row{"activityId": 815}
	summon := gameconfig.Row{"activityId": 815, "summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(10)}}}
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
	if er := call(a, "summon", summon, true); er == nil {
		t.Fatal("forced rollback missing")
	}
	r, err := b.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 777 {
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
	mil, readErr := e.sixCampPeakMilitary(r)
	if err != nil || readErr != nil || mil.Troops[1].Count != 10 || mil.Reserve != 0 || mil.Troops[1].Max != 100 || Get(r, Key(19147, 1)) != 777 || Get(r, 21147) != 888 {
		t.Fatal("military persistence", err)
	}
	home := mil.Troops[1].Home
	var target int64
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") == 2 && tile.N("city") == cfg.Get("SixCampTile", home).N("city") && sixCampNear(cfg.Get("SixCampTile", home), tile) {
			target = tile.N("tid")
			break
		}
	}
	if target == 0 {
		t.Fatal("no home neighbour")
	}
	movement := gameconfig.Row{"activityId": 815, "soldierType": 1, "pathList": []any{home, target}, "homePathList": []any{}}
	if er := call(a, "move", movement, true); er == nil {
		t.Fatal("movement rollback absent")
	}
	wr, _ := b.LoadOrCreate(world, makers[world])
	mv, _ := e.sixCampPeakMap(wr)
	if len(mv.Marches) != 0 {
		t.Fatal("movement rollback leaked")
	}
	wins.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			er := call(store, "move", movement, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate move", wins.Load())
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if !mil.Troops[1].Moving || mil.Troops[1].Home != home {
		t.Fatal("moving state not durable")
	}
	speed := gameconfig.Row{"activityId": 815, "soldierType": 1}
	if er := call(c, "speedUp", speed, true); er == nil {
		t.Fatal("speed rollback absent")
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 101000)) != 1 {
		t.Fatal("speed rollback spent")
	}
	wins.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			er := call(store, "speedUp", speed, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("speed overspend", wins.Load())
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.SpeedUsed != 1 || mil.SpeedShown != 0 {
		t.Fatal("early count would double original +=")
	}
	displayKey := Key(13147, mil.Period*1000)
	ack := func(id, v int64, abort bool) error {
		_, er := c.Transaction(acc, makers[acc], func(r *storage.Role) error {
			if er := e.SixCampPeakDisplayAck(r, id, v); er != nil {
				return er
			}
			if abort {
				return errors.New("abort ack")
			}
			return nil
		})
		return er
	}
	if er := ack(displayKey, 1, true); er == nil {
		t.Fatal("ack rollback absent")
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.SpeedShown != 0 {
		t.Fatal("ack rollback leaked")
	}
	if er := ack(displayKey, 1, false); er != nil {
		t.Fatal(er)
	}
	if er := ack(displayKey, 0, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.SpeedShown != 1 || Get(r, displayKey) != 0 {
		t.Fatal("ack changed normal state or lost authoritative count")
	}
	for _, bad := range [][2]int64{{displayKey, 2}, {displayKey - 100000, 1}, {2147, mil.SyncCD + 1}, {Key(19147, 1), 99}} {
		if er := ack(bad[0], bad[1], false); !IsRefusal(er) {
			t.Fatal("bad display accepted", bad, er)
		}
	}

	now = now.Add(time.Minute)
	ping := gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}
	if er := call(c, "ping", ping, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].Moving || mil.Troops[1].Home != target || mil.Troops[1].ArrivedAt == 0 {
		t.Fatal("arrival absent")
	}
	arrived := mil.Troops[1].ArrivedAt
	now = now.Add(time.Second)
	if er := call(c, "ping", ping, false); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Troops[1].ArrivedAt != arrived {
		t.Fatal("ping changed arrival")
	}

	if p := os.Getenv("SHIGUANG_SIX_CAMP_MILITARY_FIXTURE"); p != "" {
		dt, er := e.SixCampPeakAttributes(r)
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
	if er := call(c, "useCavalryItem", gameconfig.Row{"activityId": 815, "useCount": 1}, true); er == nil {
		t.Fatal("item rollback absent")
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 110193)) != 1 {
		t.Fatal("item rollback leaked")
	}
	if er := call(c, "useCavalryItem", gameconfig.Row{"activityId": 815, "useCount": 1}, false); er != nil {
		t.Fatal(er)
	}
	if er := call(c, "useCavalryItem", gameconfig.Row{"activityId": 815, "useCount": 1}, false); !IsRefusal(er) {
		t.Fatal("item overspend", er)
	}
	r, _ = c.LoadOrCreate(acc, makers[acc])
	mil, _ = e.sixCampPeakMilitary(r)
	if mil.Reserve != 2 || Get(r, Key(13005, 110193)) != 0 || Get(r, 21147) != 888 {
		t.Fatal("reserve item state")
	}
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
	if er := call(c, "summon", summon, false); !IsRefusal(er) {
		t.Fatal("departed member used peak army", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := call(c, "summon", summon, false); !IsRefusal(er) {
		t.Fatal("old period entry accepted", er)
	}
}
