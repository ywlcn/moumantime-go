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

func TestSixCampPeakCommandConcurrentReopen(t *testing.T) {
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

	var city int64
	for _, r := range cfg.Tables["SixCampTile"] {
		if r.N("mapType") == 2 && r.N("city") > 0 {
			city = r.N("tid")
			break
		}
	}
	command := func(st *storage.Store, account, op string, args gameconfig.Row, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], rs); er != nil {
				return er
			}
			args["activityId"] = 815
			_, er := e.SixCampPeakCommandApply(rs[world], rs[account], op, args)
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
	appoint := gameconfig.Row{"commanderList": []any{int64(2003)}}
	mark := func(text string) gameconfig.Row { return gameconfig.Row{"tileTid": city, "type": 1, "text": text} }
	if er := command(a, member, "setCommander", appoint, false); !IsRefusal(er) {
		t.Fatal("member appointed", er)
	}
	if er := command(a, acc, "setCommander", appoint, true); er == nil {
		t.Fatal("rollback missing")
	}
	if er := command(b, member, "setStrategicObj", mark("denied"), false); !IsRefusal(er) {
		t.Fatal("rollback leaked", er)
	}
	if er := command(a, acc, "setCommander", appoint, false); er != nil {
		t.Fatal(er)
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := command(st, member, "setStrategicObj", mark(fmt.Sprint(i)), false); er != nil {
				t.Error(er)
			} else {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 12 {
		t.Fatal(wins.Load())
	}
	c := open()
	defer c.Close()
	for _, account := range []string{acc, member} {
		r, er := c.LoadOrCreate(account, makers[account])
		if er != nil {
			t.Fatal(er)
		}
		m, er := e.sixCampPeakMilitary(r)
		if er != nil || m.Command == nil || m.Command.Tile != city || len(m.Command.Commanders) != 1 {
			t.Fatal("sync/reopen", m, er)
		}
		if Get(r, 61147) != 0 {
			t.Fatal("812 leaked")
		}
	}
	if er := command(c, member, "setStrategicObj", mark("rollback"), true); er == nil {
		t.Fatal("strategy rollback")
	}
	r, _ := c.LoadOrCreate(member, makers[member])
	m, _ := e.sixCampPeakMilitary(r)
	if m.Command.Text == "rollback" {
		t.Fatal("strategy rollback leaked")
	}
	if er := command(a, acc, "setCommander", gameconfig.Row{"commanderList": []any{}}, false); er != nil {
		t.Fatal(er)
	}
	if er := command(b, member, "setStrategicObj", mark("revoked"), false); !IsRefusal(er) {
		t.Fatal("revocation", er)
	}
	if er := command(a, acc, "setStrategicObj", gameconfig.Row{"tileTid": 0, "type": 0, "text": "", "tileList": []any{0, 0, 0}}, false); er != nil {
		t.Fatal(er)
	}
}
