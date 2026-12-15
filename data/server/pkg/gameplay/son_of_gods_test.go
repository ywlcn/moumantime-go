package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSonOfGodsActualLevelsRankAndConcurrentReward(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("gods-fast-%d", time.Now().UnixNano())
	peerAccount := account + "-peer"
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91820, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5057), true)
		r.Set(Key(2004, 2040), true)
		r.Set(Key(13005, 110210), 10000)
		r.Set(1061, 1)
		return r
	}
	peerMaker := func() *storage.Role { r := maker(); r.Account = peerAccount; r.ID++; return r }
	tx := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	initRole := func(r *storage.Role) error {
		for _, id := range []int64{1, 2} {
			if er := e.UnlockEgyptGod(r, id); er != nil {
				return er
			}
		}
		_, er := e.SonOfGods(r, nil, "toggle", 601)
		return er
	}
	if er := tx(a, func(r *storage.Role) error {
		if er := initRole(r); er != nil {
			return er
		}
		if er := e.LevelEgyptGod(r, 1); er != nil {
			return er
		}
		return e.SonOfGodsProject(r)
	}); er != nil {
		t.Fatal(er)
	}
	peer, er := a.Transaction(peerAccount, peerMaker, initRole)
	if er != nil {
		t.Fatal(er)
	}
	r, _ := a.LoadOrCreate(account, maker)
	args := map[string]any{"rankTid": int64(601)}
	view, er := e.SonOfGodsRank(r, []*storage.Role{peer}, "getRank", args)
	if er != nil {
		t.Fatal(er)
	}
	rank := view.(*RankResult)
	if rank.MyRank != 1 || rank.MyValue != 2 || len(rank.List) != 30 {
		t.Fatal(rank)
	}
	r.Set(1052, 10)
	if err := e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityQuery(r, []*storage.Role{peer}, 851, "getGroupInfo", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	progress, err := e.activityProgress(r, 851)
	if err != nil || progress.Progress[1] != 2 {
		t.Fatal("union query replaced actual god-level objective", progress, err)
	}
	if er := tx(a, func(r *storage.Role) error { _, er := e.SonOfGods(r, nil, "toggle", 602); return er }); !IsRefusal(er) {
		t.Fatal("cooldown", er)
	}
	now = now.Add(61 * time.Second)
	if er := tx(a, func(r *storage.Role) error { _, er := e.SonOfGods(r, nil, "toggle", 602); return er }); er != nil {
		t.Fatal(er)
	}
	now = now.Add(61 * time.Second)
	if er := tx(a, func(r *storage.Role) error { _, er := e.SonOfGods(r, nil, "toggle", 601); return er }); er != nil {
		t.Fatal(er)
	}
	_, end, _ := e.activityPeriod()
	now = time.Unix(end+1, 0)
	if er := tx(a, func(r *storage.Role) error {
		if er := e.LevelEgyptGod(r, 1); er != nil {
			return er
		}
		return e.SonOfGodsProject(r)
	}); er != nil {
		t.Fatal(er)
	}
	r, _ = a.LoadOrCreate(account, maker)
	state, _ := e.sonOfGodsState(r)
	if state.Scores[601] != 2 || Get(r, Key(13113, 1)) != 3 {
		t.Fatal("settlement freeze")
	}
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	claim := func(r *storage.Role) error {
		_, er := e.LimitedReceipt(r, nonce, 1, "activity.getRankReward", args, func(c *storage.Role) (any, error) {
			return e.SonOfGodsRank(c, []*storage.Role{peer}, "getRankReward", args)
		})
		return er
	}
	abort := errors.New("abort")
	if er := tx(a, func(r *storage.Role) error {
		if er := claim(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if er := tx(s, claim); er != nil {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, er = c.LoadOrCreate(account, maker)
	if er != nil {
		t.Fatal(er)
	}
	if Get(r, Key(13005, 101000)) != 100 || Get(r, Key(2017, 851*10000+601)) != 1 {
		t.Fatal("rank award repeat")
	}
	if _, er := e.SonOfGodsRank(r, []*storage.Role{peer}, "getRankReward", args); !IsRefusal(er) {
		t.Fatal("duplicate claim", er)
	}
	if _, er := e.SonOfGods(r, nil, "toggle", 602); !IsRefusal(er) {
		t.Fatal("locked selection", er)
	}
}
