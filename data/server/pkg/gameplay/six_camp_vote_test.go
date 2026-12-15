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

func TestSixCampVoteConcurrentRollbackFreezeReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 18, 16, 30, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("six-vote-%d", time.Now().UnixNano())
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
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var result *SixCampVoteReply
	call := func(store *storage.Store, hero int64, abort bool) error {
		_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			op := "getVoteInfo"
			if hero != 0 {
				op = "postVote"
			}
			data, er := e.SixCampVote(rs[world], rs[acc], op, gameconfig.Row{"activityId": 812, "chooseHero": hero})
			if er == nil && abort {
				return fmt.Errorf("rollback vote")
			}
			_ = data
			return er
		})
		return er
	}
	if call(a, 1, true) == nil {
		t.Fatal("rollback absent")
	}
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			store := a
			if i%2 == 1 {
				store = b
			}
			errs <- call(store, 2, false)
		}(i)
	}
	for i := 0; i < 12; i++ {
		if er := <-errs; er != nil {
			t.Fatal(er)
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		data, er := e.SixCampVote(rs[world], rs[acc], "getVoteInfo", gameconfig.Row{"activityId": 812})
		if er != nil {
			return er
		}
		result = data.(*SixCampVoteReply)
		if result.MyChooseHero != 2 || result.HeroList[1].VoteNum != 1 || len(result.HeroList[1].PlayerList) != 1 {
			t.Fatal("duplicate vote", result)
		}
		_, er = e.SixCampVote(rs[world], rs[acc], "postVote", gameconfig.Row{"activityId": 812, "chooseHero": 3})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, hero := range []int64{-1, 4} {
		if er := call(a, hero, false); !IsRefusal(er) {
			t.Fatal("invalid hero", er)
		}
	}
	reopened := open()
	defer reopened.Close()
	_, err = reopened.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		data, er := e.SixCampVote(rs[world], rs[acc], "getVoteInfo", gameconfig.Row{"activityId": 812})
		if er != nil {
			return er
		}
		result = data.(*SixCampVoteReply)
		if result.MyChooseHero != 3 || result.HeroList[1].VoteNum != 0 || result.HeroList[2].VoteNum != 1 {
			t.Fatal("switch not persisted", result)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if er := call(a, 1, false); !IsRefusal(er) {
		t.Fatal("closed vote accepted", er)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		base, er := e.SixCampBase(rs[world], rs[acc], "playerBaseData", gameconfig.Row{"activityId": 812})
		if er != nil {
			return er
		}
		if base.(map[string]any)["hero"].(int64) != 3 {
			t.Fatal("winner not projected")
		}
		state, er := readPrivate[*SixCampVotes](rs[world], "six-camp:votes")
		if er != nil {
			return er
		}
		if !state.Guilds[3001].Frozen {
			t.Fatal("not frozen")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_VOTE_FIXTURE"); p != "" {
		raw, er := json.Marshal(result)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		data, er := e.SixCampVote(rs[world], rs[acc], "getVoteInfo", gameconfig.Row{"activityId": 812})
		if er != nil {
			return er
		}
		reply := data.(*SixCampVoteReply)
		if reply.MyChooseHero != 0 {
			t.Fatal("old period vote retained")
		}
		for _, hero := range reply.HeroList {
			if hero.VoteNum != 0 {
				t.Fatal("old tally retained")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
