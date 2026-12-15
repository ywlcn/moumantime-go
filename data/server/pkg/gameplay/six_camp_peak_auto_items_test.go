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

func TestSixCampPeakAutoItemsConcurrentReopen(t *testing.T) {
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

	action := func(st *storage.Store, op string, args gameconfig.Row, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			args["activityId"] = 815
			var er error
			out, er = e.SixCampPeakAutoItems(rs[world], rs[acc], op, args)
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
	if _, er := action(a, "autoUseItem", gameconfig.Row{"count": 1, "autoUseItem": false}, true); er == nil {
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
			_, er := action(st, "autoUseItem", gameconfig.Row{"count": 1, "autoUseItem": false}, false)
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
	if _, er := action(a, "backAutoUseItem", gameconfig.Row{}, true); er == nil {
		t.Fatal("refund rollback")
	}
	if _, er := action(a, "backAutoUseItem", gameconfig.Row{}, false); er != nil {
		t.Fatal(er)
	}
	if _, er := action(a, "backAutoUseItem", gameconfig.Row{}, false); !IsRefusal(er) {
		t.Fatal("double refund", er)
	}
	// Force a genuine owned home unit deficit; no battle result is claimed by this fixture.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampPeakMapCommand(rs[world], rs[acc], nil, "syncPower", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}); er != nil {
			return er
		}
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		m.Reserve = 0
		m.Last = e.Sec()
		m.Remainder = 0
		t := m.Troops[1]
		t.Count = 0
		t.AutoSummon = true
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = action(a, "autoUseItem", gameconfig.Row{"count": 1, "autoUseItem": true}, false); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.sixCampPeakItemDeposit(r)
	if err != nil || v.Count != 0 || len(v.Records) != 1 || v.Records[0].CostCount != 1 {
		t.Fatal("actual consumption", v, err)
	}
	m, err := e.sixCampPeakMilitary(r)
	if err != nil || m.Troops[1].Count != 1 {
		t.Fatal("troop not restored", m, err)
	}
	if Get(r, Key(19147, 1)) != 777 || Get(r, 21147) != 888 {
		t.Fatal("812 changed")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[acc].Set(Key(13005, 110193), 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err = action(a, "autoUseItem", gameconfig.Row{"count": 2, "autoUseItem": false}, false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = action(c, "backAutoUseItem", gameconfig.Row{}, false); err != nil {
		t.Fatal("rollover escrow unavailable", err)
	}
}
