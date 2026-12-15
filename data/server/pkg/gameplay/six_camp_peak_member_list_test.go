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

func TestSixCampPeakMemberListConcurrentReopen(t *testing.T) {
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
	run := func(st *storage.Store, kind int64, abort bool) (*ActivityRankListResult, error) {
		var out *ActivityRankListResult
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], rs); er != nil {
				return er
			}
			var er error
			out, er = e.SixCampPeakRankList(rs[world], rs[member], rs, gameconfig.Row{"activityId": 815, "rankType": kind, "bigRankType": 227})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return out, er
	}
	initial, err := run(a, 1, false)
	if err != nil || initial.RankMsg.MyRank != 2 || initial.RankMsg.MyValue != "10" {
		t.Fatal("tie rank", initial, err)
	}
	r, err := a.LoadOrCreate(world, makers[world])
	if err != nil || len(r.Data["six-camp-peak:final-ranks"]) != 0 {
		t.Fatal("premature final freeze", err)
	}
	now = time.Unix(start+144*3600+61, 0)
	if _, er := run(a, 1, true); er == nil {
		t.Fatal("rollback missing")
	}
	r, err = b.LoadOrCreate(world, makers[world])
	if err != nil || len(r.Data["six-camp-peak:final-ranks"]) != 0 {
		t.Fatal("freeze rollback leaked", err)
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
			out, er := run(st, 1, false)
			if er != nil || out.RankMsg.MyValue != "10" || out.RankMsg.MyRank != 2 {
				t.Error("concurrent frozen rank", out, er)
			}
		}(i)
	}
	wg.Wait()
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[member])
		if er != nil {
			return er
		}
		m.Merit = 999
		return writePrivate(rs[member], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	out, err := run(c, 1, false)
	if err != nil || out.RankMsg.MyValue != "10" || out.RankMsg.MyRank != 2 {
		t.Fatal("final rank drift", out, err)
	}
	unions, err := run(c, 2, false)
	if err != nil || unions.RankMsg.MyRank != 1 {
		t.Fatal(unions, err)
	}
	var list struct {
		Rows []map[string]any `json:"rankInfo"`
	}
	if err = json.Unmarshal([]byte(unions.RankMsg.RankList), &list); err != nil || len(list.Rows) != 1 {
		t.Fatal(list, err)
	}
	for _, bad := range []gameconfig.Row{{"activityId": 812, "rankType": 1, "bigRankType": 227}, {"activityId": 815, "rankType": 3, "bigRankType": 227}, {"activityId": 815, "rankType": 1, "bigRankType": 147}} {
		_, er := c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampPeakRankList(rs[world], rs[member], rs, bad)
			return er
		})
		if !IsRefusal(er) {
			t.Fatal("bad partition", er)
		}
	}
	check := func(st *storage.Store) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			out, er := e.SixCampPeakMemberList(rs[world], rs[member], rs, gameconfig.Row{"activityId": 815, "unionId": 3001})
			if er != nil {
				return er
			}
			list := out.(map[string]any)["memberList"].([]any)
			if len(list) != 2 {
				return errors.New("missing actual members")
			}
			for _, raw := range list {
				row := gameconfig.Row(raw.(map[string]any))
				if row.N("score") != 10 || row.N("roleId") <= 0 || row.N("position") < 1 || row.N("position") > 2 {
					return fmt.Errorf("frozen member score drift: %#v", row)
				}
			}
			if _, er = e.SixCampPeakMemberList(rs[world], rs[member], rs, gameconfig.Row{"activityId": 815, "unionId": 9999}); !IsRefusal(er) {
				return errors.New("outside target accepted")
			}
			return nil
		})
		return er
	}
	if err = check(c); err != nil {
		t.Fatal(err)
	}
	var reads sync.WaitGroup
	for i := 0; i < 12; i++ {
		reads.Add(1)
		go func(i int) {
			defer reads.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := check(st); er != nil {
				t.Error(er)
			}
		}(i)
	}
	reads.Wait()
}
