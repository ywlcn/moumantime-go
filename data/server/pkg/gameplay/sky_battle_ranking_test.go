package gameplay

import (
	"encoding/json"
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

func TestSkyBattleRankingConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, er = storage.OpenConfig(path)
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
	prefix := fmt.Sprintf("sky-rank-%d", time.Now().UnixNano())
	account, world := prefix+"-actor", prefix+"-world"
	makers := map[string]func() *storage.Role{account: func() *storage.Role { return &storage.Role{Account: account, ID: 22331, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 22332, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[account]
		r.Set(Key(2004, 8029), true)
		r.Set(1061, 1)
		team := SkyBattleTeam{ID: 1, Captain: r.ID, Name: "真实测试队", Members: []SkyBattleMember{{Account: account, PlayerID: r.ID, FormationPower: 100}}}
		book := &SkyBattleRoomBook{Period: start, Rooms: []SkyBattleRoom{{ID: 1, Teams: []SkyBattleRoomTeam{{Team: team, Floor: 2, ReachSeconds: 10}}}}}
		if er := writePrivate(rs[world], skyBattleRoomKey, book); er != nil {
			return er
		}
		return writePrivate(rs[world], skyBattleFinalRoomKey, book)
	})
	if err != nil {
		t.Fatal(err)
	}
	query := func(s *storage.Store, op string, tid int64, abort bool) (any, error) {
		var data any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			data, er = e.SkyBattleRank(rs[world], rs[account], op, tid, 1)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback rank claim")
			}
			return nil
		})
		return data, er
	}
	if _, er := query(a, "getRankReward", 2310, true); er == nil {
		t.Fatal("abort")
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := query(s, "getRankReward", 2310, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("claim winners", wins.Load())
	}
	if _, er := query(a, "getCommonRankReward", 2311, false); er != nil {
		t.Fatal(er)
	}
	if _, er := query(b, "getRankReward", 2311, false); !IsRefusal(er) {
		t.Fatal("duplicate final claim")
	}
	c := open()
	defer c.Close()
	r, er := c.LoadOrCreate(account, makers[account])
	if er != nil {
		t.Fatal(er)
	}
	if Get(r, Key(13005, 101000)) != 11 {
		t.Fatal("rank assets", Get(r, Key(13005, 101000)))
	}
	v, er := query(c, "rankState", 2310, false)
	if er != nil || v.(map[string]any)["reward"] != true || v.(map[string]any)["myValue"] != "8" {
		t.Fatal("rank reopened", v, er)
	}
	w, er := c.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	ch, er := readPrivate[[]SkyBattleChampion](w, skyBattleChampionsKey)
	if er != nil || len(ch) != 1 {
		t.Fatal("final champion side effect", ch, er)
	}
	now = time.Unix(start+4*86400+7200, 0)
	if _, er := e.SkyBattleRank(w, r, "getRankReward", 2311, 1); !IsRefusal(er) {
		t.Fatal("early claim")
	}
	now = time.Unix(start+7*86400+3600, 0)
	v, er = e.SkyBattleRank(w, r, "rankState", 2310, 1)
	if er != nil || v.(map[string]any)["myRank"] != int64(0) || v.(map[string]any)["reward"] != false {
		t.Fatal("new period", v, er)
	}
	if er = e.SkyBattleDisplayPeriod(r); er != nil || Get(r, Key(2017, 805*10000+2310)) != 0 {
		t.Fatal("new period display")
	}
}
func TestSkyBattleRankingEmptyAndCorrupt(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC) }}
	actor := &storage.Role{ID: 99, Account: "rank-empty", Attributes: map[string]any{}}
	actor.Set(Key(2004, 8029), true)
	actor.Set(1061, 1)
	world := &storage.Role{Attributes: map[string]any{}}
	for _, tid := range []int64{2310, 2311} {
		v, er := e.SkyBattleRank(world, actor, "rankState", tid, 1)
		if er != nil || v.(map[string]any)["myRank"] != int64(0) {
			t.Fatal(v, er)
		}
		if _, er = e.SkyBattleRank(world, actor, "getRankReward", tid, 1); !IsRefusal(er) {
			t.Fatal("empty claim")
		}
	}
	if len(world.Data) > 0 {
		t.Fatal("empty rank manufactured state")
	}
	world.Data = map[string]json.RawMessage{skyBattleSettleKey: []byte("{")}
	if _, er := e.SkyBattleRank(world, actor, "rankState", 2310, 1); er == nil || IsRefusal(er) {
		t.Fatal("corrupt settlement hidden", er)
	}
}
