package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampAutoSpeedConcurrentRollbackReopen(t *testing.T) {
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
	acc := fmt.Sprintf("six-auto-speed-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{ID: 2001, Account: acc, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{ID: 2002, Account: world, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}}}); er != nil {
			return er
		}
		if _, er := e.SixCampBase(rs[world], r, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
			return er
		}
		if _, er := e.SixCampMilitary(rs[world], r, "syncPower", gameconfig.Row{"activityId": 812}); er != nil {
			return er
		}
		return e.Grant(r, NewAward(), 101000, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, count int64, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampAutoSpeed(rs[world], rs[acc], "autoSpeedUp", gameconfig.Row{"activityId": 812, "count": count, "autoSpeedUp": true, "maxMoveTime": 10})
			if er == nil && abort {
				return fmt.Errorf("abort item spend")
			}
			return er
		})
		return er
	}
	if err = call(a, 1, true); err == nil {
		t.Fatal("rollback absent")
	}
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- call(s, 1, false)
		}(i)
	}
	wins := 0
	for i := 0; i < 12; i++ {
		er := <-errs
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate reserve item", wins)
	}
	for _, n := range []int64{-1, 1001} {
		if er := call(a, n, false); !IsRefusal(er) {
			t.Fatal("invalid request accepted", n, er)
		}
	}
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}

	if Get(r, 33147) != 1 || Get(r, Key(13005, 101000)) != 0 || Get(r, 35147) != 1 {
		t.Fatal("deposit reopen mismatch")
	}

	// Deposit stays escrow until an actual march needs shortening.
	var exported any
	now = now.Add(time.Minute)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if _, er := e.SixCampMilitary(rs[world], r, "summon", gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(1)}}}); er != nil {
			return er
		}
		home := Get(r, Key(44147, 1))
		var target int64
		for _, tile := range cfg.Tables["SixCampTile"] {
			if tile.N("mapType") == 1 && tile.N("city") == cfg.Get("SixCampTile", home).N("city") && sixCampNear(cfg.Get("SixCampTile", home), tile) {
				target = tile.N("tid")
				break
			}
		}
		if target == 0 {
			t.Fatal("home neighbor absent")
		}
		if _, er := e.SixCampMove(rs[world], r, "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": []any{home, target}, "homePathList": []any{}}); er != nil {
			return er
		}
		marches, er := e.sixCampMarches(rs[world])
		if er != nil {
			return er
		}
		march := marches.Rows[sixCampMarchKey(r.ID, 1)]
		if Get(r, 33147) != 0 || march.Info.SpeedUpCount != 1 || e.sixCampMarchRemainingMS(&march.Info) > 10000 {
			t.Fatal("actual march not sped")
		}
		exported, er = e.SixCampAutoSpeed(rs[world], r, "getSpeedUpRecord", gameconfig.Row{"activityId": 812})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	records := exported.(*SixCampSpeedRecords)
	if len(records.RecordList) != 1 || records.RecordList[0].SpeedUpCount != 1 {
		t.Fatal(records)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if er := e.Grant(r, NewAward(), 101000, 3); er != nil {
			return er
		}
		_, er := e.SixCampAutoSpeed(rs[world], r, "autoSpeedUp", gameconfig.Row{"activityId": 812, "count": 3, "autoSpeedUp": false, "maxMoveTime": 10})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	refund := func(store *storage.Store, abort bool) error {
		_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampAutoSpeed(rs[world], rs[acc], "backAutoSpeedUp", gameconfig.Row{"activityId": 812})
			if er == nil && abort {
				return fmt.Errorf("rollback refund")
			}
			return er
		})
		return er
	}
	if refund(a, true) == nil {
		t.Fatal("refund rollback absent")
	}
	for i := 0; i < 12; i++ {
		go func(i int) {
			store := a
			if i%2 == 1 {
				store = b
			}
			errs <- refund(store, false)
		}(i)
	}
	wins = 0
	for i := 0; i < 12; i++ {
		er := <-errs
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate refund", wins)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if _, er := e.SixCampAutoSpeed(rs[world], r, "autoSpeedUp", gameconfig.Row{"activityId": 812, "count": 3, "autoSpeedUp": false, "maxMoveTime": 20}); er != nil {
			return er
		}
		now = now.Add(7 * 24 * time.Hour)
		if er := e.SixCampMilitarySync(r); er != nil {
			return er
		}
		if Get(r, 33147) != 0 || Get(r, Key(13005, 101000)) != 3 || Get(r, 35147) != 0 {
			t.Fatal("automatic ended refund absent")
		}
		if er := e.SixCampMilitarySync(r); er != nil {
			return er
		}
		if Get(r, Key(13005, 101000)) != 3 {
			t.Fatal("ended duplicate refund")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err = reopened.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_SPEED_FIXTURE"); p != "" {
		snapshot, er := r.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.Marshal(map[string]any{"attributes": snapshot, "records": exported})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
