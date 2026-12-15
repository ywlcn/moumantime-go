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

func TestSixCampPeakWorshipEligibility(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	for _, kind := range []string{"no-emperor", "nonparticipant", "late-member", "left-guild", "wrong-account", "missing-emperor", "wrong-emperor", "receipt-owner", "locked", "other-activity"} {
		t.Run(kind, func(t *testing.T) {
			actor := &storage.Role{ID: 2, Account: "actor", Attributes: map[string]any{}}
			actor.Set(Key(2004, 1034), true)
			emperor := &storage.Role{ID: 1, Account: "emperor", Attributes: map[string]any{}}
			shared := &storage.Role{ID: 99, Account: "world", Attributes: map[string]any{}}
			roster := &SixCampPeakWorld{Period: start, FrozenAt: start + 86400, ImperialSettledAt: start + 144*3600, Candidates: []SixCampPeakUnion{{UnionID: 7, Members: []int64{1, 2}}}, Records: []SixCampPeakImperialRecord{{CityTid: 1, PlayerID: 1, UnionID: 7}}}
			v := &SixCampPeakMapState{Period: start, Entered: map[int64]SixCampPeakEntry{1: {Account: "emperor", Union: 7}, 2: {Account: "actor", Union: 7}}, Tiles: map[int64]*SixCampTileState{}}
			u := &UnionRegistry{Guilds: map[int64]*UnionData{7: {ID: 7, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: "emperor"}, 2: {ID: 2, Account: "actor"}}}}}
			players := map[string]*storage.Role{"actor": actor, "emperor": emperor}
			id := int64(815)
			switch kind {
			case "no-emperor":
				roster.Records = nil
			case "nonparticipant":
				delete(v.Entered, 2)
			case "late-member":
				roster.Candidates[0].Members = []int64{1}
			case "left-guild":
				delete(u.Guilds[7].Members, 2)
			case "wrong-account":
				v.Entered[2] = SixCampPeakEntry{Account: "other", Union: 7}
			case "missing-emperor":
				delete(players, "emperor")
			case "wrong-emperor":
				emperor.ID = 3
			case "receipt-owner":
				if er := writePrivate(actor, "six-camp-peak:worship", &SixCampPeakWorshipReceipt{Period: start, PlayerID: 8, Account: "other"}); er != nil {
					t.Fatal(er)
				}
			case "locked":
				actor.Set(Key(2004, 1034), false)
			case "other-activity":
				id = 812
			}
			for key, value := range map[string]any{"six-camp-peak:world": roster, "six-camp-peak:map": v, "unions": u} {
				if er := writePrivate(shared, key, value); er != nil {
					t.Fatal(er)
				}
			}
			if _, er := e.SixCampPeakWorship(shared, actor, players, gameconfig.Row{"activityId": id}); er == nil {
				t.Fatal("invalid worship accepted", kind)
			}
			if Get(actor, Key(13005, 101000)) != 0 || Get(emperor, Key(13005, 101000)) != 0 {
				t.Fatal("refusal altered assets")
			}
		})
	}
}

func TestSixCampPeakWorshipConcurrentReopen(t *testing.T) {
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
	cutoff := start + 144*3600
	var titleTile int64
	for _, r := range cfg.Tables["SixCampTile"] {
		if r.N("mapType") == 2 && r.N("city") == 1 && (titleTile == 0 || r.N("tid") < titleTile) {
			titleTile = r.N("tid")
		}
	}
	// Explicit ownership boundary fixture, not a claimed end-to-end conquest.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		v.Tiles[titleTile] = &SixCampTileState{Tile: titleTile, Camp: 101}
		return writePrivate(rs[world], "six-camp-peak:map", v)
	})
	if err != nil {
		t.Fatal(err)
	}

	run := func(st *storage.Store, who string, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], rs); er != nil {
				return er
			}
			_, er := e.SixCampPeakWorship(rs[world], rs[who], rs, gameconfig.Row{"activityId": 815})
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
	now = time.Unix(cutoff+60, 0)
	if er := run(a, member, false); !IsRefusal(er) {
		t.Fatal("settlement boundary", er)
	}
	now = time.Unix(cutoff+61, 0)
	if er := run(a, acc, false); !IsRefusal(er) {
		t.Fatal("self worship", er)
	}
	if er := run(a, member, true); er == nil {
		t.Fatal("rollback missing")
	}
	for _, who := range []string{acc, member} {
		r, er := b.LoadOrCreate(who, makers[who])
		if er != nil || Get(r, Key(13005, 101000)) != 0 {
			t.Fatal("rollback leaked assets", er)
		}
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
			if er := run(st, member, false); er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate worship", wins.Load())
	}
	c := open()
	defer c.Close()
	if er := run(c, member, false); !IsRefusal(er) {
		t.Fatal("reopen replay", er)
	}
	for _, who := range []string{acc, member} {
		r, er := c.LoadOrCreate(who, makers[who])
		if er != nil || Get(r, Key(13005, 101000)) != 1 {
			t.Fatal("incorrect exact worship reward", er)
		}
	}
	r, err := c.LoadOrCreate(member, makers[member])
	if err != nil {
		t.Fatal(err)
	}
	projected, err := e.SixCampPeakWorshipAttributes(r)
	if err != nil || projected[1] != true {
		t.Fatal("receipt projection", err)
	}
}
