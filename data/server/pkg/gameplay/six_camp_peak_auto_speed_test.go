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

func TestSixCampPeakAutoSpeedConcurrentReopen(t *testing.T) {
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
		r.Set(Key(13005, 101000), 1)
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

	action := func(st *storage.Store, op string, args gameconfig.Row, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			args["activityId"] = 815
			var er error
			out, er = e.SixCampPeakAutoSpeed(rs[world], rs[acc], op, args)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return e.SixCampPeakBattleClock(rs[world], rs)
		})
		return out, er
	}
	if _, er := action(a, "autoSpeedUp", gameconfig.Row{"count": 1, "autoSpeedUp": false, "maxMoveTime": 10}, true); er == nil {
		t.Fatal("rollback")
	}
	var success atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			_, er := action(st, "autoSpeedUp", gameconfig.Row{"count": 1, "autoSpeedUp": false, "maxMoveTime": 10}, false)
			if er == nil {
				success.Add(1)
			} else if !IsRefusal(er) {
				errs <- er
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		t.Fatal(er)
	}
	if success.Load() != 1 {
		t.Fatal("deposit race", success.Load())
	}
	if _, er := action(a, "backAutoSpeedUp", gameconfig.Row{}, true); er == nil {
		t.Fatal("refund rollback")
	}
	if _, er := action(a, "backAutoSpeedUp", gameconfig.Row{}, false); er != nil {
		t.Fatal(er)
	}
	if _, er := action(a, "backAutoSpeedUp", gameconfig.Row{}, false); !IsRefusal(er) {
		t.Fatal("double refund", er)
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[acc].Set(Key(13005, 101000), 30); return nil })
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Minute)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if _, er := e.SixCampPeakMapCommand(rs[world], r, nil, "syncPower", gameconfig.Row{"activityId": 815}); er != nil {
			return er
		}
		if _, er := e.SixCampPeakMapCommand(rs[world], r, nil, "useCavalryItem", gameconfig.Row{"activityId": 815, "useCount": 1}); er != nil {
			return er
		}
		if _, er := e.SixCampPeakAutomatic(rs[world], r, "setAutoSummon", gameconfig.Row{"activityId": 815, "soldierType": 1, "auto": true}); er != nil {
			return er
		}
		m, er := e.sixCampPeakMilitary(r)
		if er != nil {
			return er
		}
		home := m.Troops[1].Home
		var target int64
		for _, row := range cfg.Tables["SixCampTile"] {
			if row.N("mapType") == 2 && row.N("city") == 0 && sixCampNear(cfg.Get("SixCampTile", home), row) {
				target = row.N("tid")
				break
			}
		}
		if target == 0 {
			return errors.New("no neighbor")
		}
		_, er = e.SixCampPeakMove(rs[world], r, "move", gameconfig.Row{"activityId": 815, "soldierType": 1, "pathList": []any{home, target}, "homePathList": []any{home, target}})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = action(a, "autoSpeedUp", gameconfig.Row{"count": 10, "autoSpeedUp": true, "maxMoveTime": 10}, true); err == nil {
		t.Fatal("speed rollback")
	}
	if _, err = action(a, "autoSpeedUp", gameconfig.Row{"count": 10, "autoSpeedUp": true, "maxMoveTime": 10}, false); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.sixCampPeakSpeedDeposit(r)
	if err != nil || len(v.Records) != 1 || v.Records[0].NewMoveTime > 10 || v.Records[0].OldMoveTime <= 10 || v.Count >= 10 {
		t.Fatal("real speed", v, err)
	}
	used := v.Records[0].SpeedUpCount
	if v.Count+used != 10 {
		t.Fatal("escrow conservation")
	}
	if Get(r, Key(19147, 1)) != 777 || Get(r, 21147) != 888 {
		t.Fatal("812 changed")
	}
	now = now.Add(7 * 24 * time.Hour)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.SixCampPeakSpeedRefund(rs[acc]) })
	if err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	v, err = e.sixCampPeakSpeedDeposit(r)
	if err != nil || v.Count != 0 || v.Enabled || Get(r, Key(13005, 101000)) != 30-used {
		t.Fatal("rollover refund", v, err)
	}
}
