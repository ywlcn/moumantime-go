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

func TestSixCampPeakRankRewardConcurrentReopen(t *testing.T) {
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

	start, _, _ := e.activityPeriod()
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, who := range []string{acc, member} {
			m, er := e.sixCampPeakMilitary(rs[who])
			if er != nil {
				return er
			}
			m.Merit = 10
			if er = writePrivate(rs[who], "six-camp-peak:military", m); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(st *storage.Store, who string, kind int64, op string, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], rs); er != nil {
				return er
			}
			_, er := e.SixCampPeakRankReward(rs[world], rs[who], rs, op, gameconfig.Row{"activityId": 815, "rankType": kind})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	now = time.Unix(start+144*3600+60, 0)
	if er := run(a, acc, 1, "peakRankClaim", false); !IsRefusal(er) {
		t.Fatal("settlement boundary", er)
	}
	now = time.Unix(start+144*3600+61, 0)
	if er := run(a, acc, 1, "peakRankClaim", true); er == nil {
		t.Fatal("rollback missing")
	}
	r, err := b.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("rollback assets", err)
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
			if er := run(st, acc, 1, "peakRankClaim", false); er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate reward", wins.Load())
	}
	if er := run(b, acc, 2, "peakRankClaim", false); er != nil {
		t.Fatal("independent union reward", er)
	}
	if er := run(b, member, 1, "peakRankClaim", false); er != nil {
		t.Fatal("second personal rank", er)
	}
	c := open()
	defer c.Close()
	if er := run(c, acc, 1, "peakRankClaim", false); !IsRefusal(er) {
		t.Fatal("reopen replay", er)
	}
	if er := run(c, acc, 1, "peakRankState", false); er != nil {
		t.Fatal(er)
	}
	for _, x := range []struct {
		a string
		n int64
	}{{acc, 8}, {member, 2}} {
		r, er := c.LoadOrCreate(x.a, makers[x.a])
		if er != nil || Get(r, Key(13005, 101000)) != x.n || Get(r, Key(2017, 815*10000+1)) != 1 {
			t.Fatal("incorrect exact rank reward", x, er)
		}
	}
}
func TestSixCampPeakRankRewardAmounts(t *testing.T) {
	for _, x := range [][4]int64{{1, 1, 1, 4}, {1, 2, 1, 2}, {1, 100, 1, 1}, {1, 101, 1, 0}, {2, 12, 1, 1}, {2, 13, 1, 0}, {1, 1, 0, 0}, {3, 1, 1, 0}} {
		if sixCampPeakRankRewardAmount(x[0], x[1], x[2]) != x[3] {
			t.Fatal(x)
		}
	}
}
