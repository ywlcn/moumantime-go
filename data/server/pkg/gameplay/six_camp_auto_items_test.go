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

func TestSixCampAutoItemsConcurrentRollbackReopen(t *testing.T) {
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
	acc := fmt.Sprintf("six-auto-items-%d", time.Now().UnixNano())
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
		return e.Grant(r, NewAward(), 110193, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, count int64, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampAutoItems(rs[world], rs[acc], "autoUseItem", gameconfig.Row{"activityId": 812, "count": count, "autoUseItem": true})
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

	if Get(r, 14147) != 1 || Get(r, Key(13005, 110193)) != 0 || Get(r, 48147) != 1 {
		t.Fatal("deposit reopen mismatch")
	}
	// Turning on alone did not spend escrow; the eligible home recruitment does.
	var exported any
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if _, er := e.SixCampAutoSummon(rs[world], r, 812, 1, true); er != nil {
			return er
		}
		if Get(r, 14147) != 0 || Get(r, Key(19147, 1)) != 1 {
			t.Fatal("actual automatic troop absent")
		}
		var er error
		exported, er = e.SixCampAutoItems(rs[world], r, "getUseItemRecord", gameconfig.Row{"activityId": 812})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	records := exported.(*SixCampAutoItemRecords)
	if len(records.RecordList) != 1 || records.RecordList[0].CostCount != 1 || records.RecordList[0].SummonCount != 1 {
		t.Fatal(records)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if _, er := e.SixCampAutoItems(rs[world], r, "autoUseItem", gameconfig.Row{"activityId": 812, "autoUseItem": false, "count": 0}); er != nil {
			return er
		}
		if er := e.Grant(r, NewAward(), 110193, 3); er != nil {
			return er
		}
		_, er := e.SixCampAutoItems(rs[world], r, "autoUseItem", gameconfig.Row{"activityId": 812, "autoUseItem": false, "count": 3})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	refund := func(store *storage.Store, abort bool) error {
		_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampAutoItems(rs[world], rs[acc], "backAutoUseItem", gameconfig.Row{"activityId": 812})
			if er == nil && abort {
				return fmt.Errorf("abort escrow refund")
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
	r, err = reopened.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 14147) != 0 || Get(r, Key(13005, 110193)) != 3 {
		t.Fatal("refund asset mismatch")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		if _, er := e.SixCampAutoItems(rs[world], r, "autoUseItem", gameconfig.Row{"activityId": 812, "count": 3, "autoUseItem": false}); er != nil {
			return er
		}
		now = now.Add(7 * 24 * time.Hour)
		if er := e.SixCampMilitarySync(r); er != nil {
			return er
		}
		if Get(r, 14147) != 3 || Get(r, 48147) != 0 {
			t.Fatal("period rollover erased escrow or enabled use")
		}
		// Membership removal is an isolated authorization fixture, not a guild UI test.
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[3001].Members, r.ID)
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		_, er = e.SixCampAutoItems(rs[world], r, "backAutoUseItem", gameconfig.Row{"activityId": 812})
		return er
	})
	if err != nil {
		t.Fatal("retired escrow refund", err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_ITEMS_FIXTURE"); p != "" {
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
