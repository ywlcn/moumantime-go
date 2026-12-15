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

func TestSixCampPeakScoreConcurrentReopen(t *testing.T) {
	cfg, er := gameconfig.Load("../gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	account := fmt.Sprintf("peak-score-%d", time.Now().UnixNano())
	world := account + "-world"
	makers := map[string]func() *storage.Role{account: func() *storage.Role { return &storage.Role{Account: account, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[account].Set(Key(2004, 1034), true)
		rs[account].Set(26147, 6)
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: account}}}}})
	})
	if er != nil {
		t.Fatal(er)
	}
	query := func(s *storage.Store, uid int64) (int64, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.SixCampPeakGroupScore(rs[world], rs[account], gameconfig.Row{"activityId": 815, "unionId": uid})
			return err
		})
		if er != nil {
			return 0, er
		}
		row := gameconfig.Row(out.(map[string]any)["groupScoreInfoList"].([]any)[0].(map[string]any))
		if row.N("rank") != 1 || row.N("floor") != 10000 || row.N("groupId") != 1 {
			t.Error("invalid score group", out)
		}
		return row.N("score"), nil
	}
	initial, er := query(a, 3001)
	if er != nil || initial != 100 {
		t.Fatal("home city must count once", initial, er)
	}
	if _, er = query(a, 3002); !IsRefusal(er) {
		t.Fatal("other union accepted", er)
	}
	var neutral int64
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") == 2 && tile.N("city") == 0 {
			neutral = tile.N("tid")
			break
		}
	}
	change := func(abort bool) error {
		_, er := a.Transaction(world, makers[world], func(r *storage.Role) error {
			v, err := e.sixCampPeakMap(r)
			if err != nil {
				return err
			}
			v.Tiles[neutral] = &SixCampTileState{Tile: neutral, Camp: 101}
			if err = writePrivate(r, "six-camp-peak:map", v); err != nil {
				return err
			}
			if abort {
				return errors.New("abort tile capture fixture")
			}
			return nil
		})
		return er
	}
	if er = change(true); er == nil {
		t.Fatal("rollback absent")
	}
	score, er := query(b, 3001)
	if er != nil || score != initial {
		t.Fatal("rollback changed score", score, er)
	}
	if er = change(false); er != nil {
		t.Fatal(er)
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
			score, err := query(s, 3001)
			if err != nil || score != initial+100 {
				t.Error("committed territory ignored", score, err)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	score, er = query(c, 3001)
	if er != nil || score != 200 {
		t.Fatal("reopen score", score, er)
	}
	r, er := c.LoadOrCreate(account, makers[account])
	if er != nil || Get(r, 26147) != 6 {
		t.Fatal("normal 812 state changed", er)
	}
	shared, _ := c.LoadOrCreate(world, makers[world])
	for k := range shared.Data {
		if len(k) >= 9 && k[:9] == "six-camp:" {
			t.Fatal("normal world state changed", k)
		}
	}
	if p := os.Getenv("SIX_PEAK_SCORE_FIXTURE"); p != "" {
		raw, _ := json.Marshal(map[string]any{"before": initial, "after": score})
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
