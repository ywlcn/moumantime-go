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

func TestSixCampPeakKingRewardEligibility(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	var title int64
	for _, r := range cfg.Tables["SixCampTile"] {
		if r.N("mapType") == 2 && r.N("city") == 11 && (title == 0 || r.N("tid") < title) {
			title = r.N("tid")
		}
	}
	for _, kind := range []string{"not-frozen-member", "not-entered", "changed-union", "identity", "empty"} {
		t.Run(kind, func(t *testing.T) {
			shared := &storage.Role{Account: "w", ID: 99, Attributes: map[string]any{}}
			r := &storage.Role{Account: "real", ID: 1, Attributes: map[string]any{}}
			roster := &SixCampPeakWorld{Period: start, FrozenAt: start + 24*3600, Candidates: []SixCampPeakUnion{{UnionID: 7, Members: []int64{1}}}}
			v := &SixCampPeakMapState{Period: start, Entered: map[int64]SixCampPeakEntry{1: {Account: "real", Union: 7}}, Tiles: map[int64]*SixCampTileState{title: {Tile: title, Camp: 101}}}
			if kind == "not-frozen-member" {
				roster.Candidates[0].Members = []int64{2}
			}
			if kind == "not-entered" {
				delete(v.Entered, 1)
			}
			if kind == "changed-union" {
				v.Entered[1] = SixCampPeakEntry{Account: "real", Union: 8}
			}
			if kind == "identity" {
				r.ID = 2
			}
			if kind == "empty" {
				v.Tiles = map[int64]*SixCampTileState{}
			}
			if er := writePrivate(shared, "six-camp-peak:world", roster); er != nil {
				t.Fatal(er)
			}
			if er := writePrivate(shared, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{7: {ID: 7, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: "real"}}}}}); er != nil {
				t.Fatal(er)
			}
			er := e.sixCampPeakFinalizeImperial(shared, v, map[string]*storage.Role{"real": r})
			if kind == "identity" {
				if !IsRefusal(er) {
					t.Fatal(er)
				}
				return
			}
			if er != nil {
				t.Fatal(er)
			}
			got, er := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
			if er != nil || len(got.Records) != 0 || got.ImperialSettledAt != start+144*3600 {
				t.Fatal("fabricated title", got, er)
			}
		})
	}
}

func TestSixCampPeakKingRewardConcurrentReopen(t *testing.T) {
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

	run := func(st *storage.Store, who, op string, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.SixCampPeakBattleClock(rs[world], map[string]*storage.Role{acc: rs[acc], member: rs[member]}); er != nil {
				return er
			}
			out, er := e.SixCampPeakKingRank(rs[world], rs[who], op, gameconfig.Row{"activityId": 815, "rankType": 1501})
			if er != nil {
				return er
			}
			if op == "peakKingRankState" && out.(map[string]any)["myRank"] != int64(1) {
				return errors.New("missing actual title")
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	now = time.Unix(cutoff+60, 0)
	if er := run(a, acc, "peakKingRankState", false); er != nil {
		t.Fatal(er)
	}
	if er := run(a, acc, "peakKingClaim", false); !IsRefusal(er) {
		t.Fatal("settle boundary", er)
	}
	now = time.Unix(cutoff+61, 0)
	if er := run(a, acc, "peakKingClaim", true); er == nil {
		t.Fatal("rollback missing")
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
			if er := run(st, acc, "peakKingClaim", false); er == nil {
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
	if er := run(b, member, "peakKingClaim", false); er != nil {
		t.Fatal("real member", er)
	}
	c := open()
	defer c.Close()
	if er := run(c, acc, "peakKingClaim", false); !IsRefusal(er) {
		t.Fatal("reopen replay", er)
	}
	for _, x := range []struct {
		a string
		n int64
	}{{acc, 8}, {member, 4}} {
		r, er := c.LoadOrCreate(x.a, makers[x.a])
		if er != nil || Get(r, Key(13005, 101000)) != x.n || Get(r, Key(2017, 815*10000+1501)) != 1 {
			t.Fatal("incorrect exact title reward", x, er)
		}
	}
}
