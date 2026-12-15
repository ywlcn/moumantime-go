package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSongRankRealJourneyTributeAndRankRewardConcurrentRollbackReopen(t *testing.T) {
	e, r, now := songRankFixture(t)
	nonce := time.Now().UnixNano()
	r.Account = fmt.Sprint("song-rank-v276-", nonce)
	r.ID = nonce%1000000000 + 5000
	r.Set(1061, nonce%1000000000+5000)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal("isolated store open failed")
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
	initial := func() *storage.Role { return songAutoClone(r) }
	_, err := a.Transaction(r.Account, initial, func(role *storage.Role) error { _, er := e.SongTravel(role, "moveToCity", []int64{21}, 0); return er })
	if err != nil {
		t.Fatal(err)
	}
	saved, err := a.LoadOrCreate(r.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	*now = Get(saved, 3164) + Get(saved, 4164)
	injected := errors.New("song-rank injected rollback")
	run := func(s *storage.Store, action func(*storage.Role) error, abort bool) error {
		_, er := s.Transaction(r.Account, initial, func(role *storage.Role) error {
			if er := action(role); er != nil {
				return er
			}
			if abort {
				return injected
			}
			return nil
		})
		return er
	}
	atomicRace := func(action func(*storage.Role) error) {
		t.Helper()
		before, er := a.LoadOrCreate(r.Account, initial)
		if er != nil {
			t.Fatal(er)
		}
		pre, _ := json.Marshal(before)
		if er = run(a, action, true); !errors.Is(er, injected) {
			t.Fatal("rollback path", er)
		}
		after, er := a.LoadOrCreate(r.Account, initial)
		if er != nil {
			t.Fatal(er)
		}
		post, _ := json.Marshal(after)
		if string(pre) != string(post) {
			t.Fatal("injected operation leaked state")
		}
		var wg sync.WaitGroup
		ch := make(chan error, 16)
		for i := 0; i < 16; i++ {
			s := a
			if i%2 == 1 {
				s = b
			}
			wg.Add(1)
			go func() { defer wg.Done(); ch <- run(s, action, false) }()
		}
		wg.Wait()
		close(ch)
		wins := 0
		for er := range ch {
			if er == nil {
				wins++
			} else if !IsRefusal(er) {
				t.Fatal(er)
			}
		}
		if wins != 1 {
			t.Fatal("duplicate transaction", wins)
		}
	}
	atomicRace(func(role *storage.Role) error { _, er := e.SongTravel(role, "arriveCity", nil, 0); return er })
	saved, err = a.LoadOrCreate(r.Account, initial)
	if err != nil || songRankStock(saved) != 3 {
		t.Fatal("actual journey loot not durable", err)
	}
	_, err = a.Transaction(r.Account, initial, func(role *storage.Role) error { _, er := e.SongTravel(role, "moveToCity", []int64{19}, 0); return er })
	if err != nil {
		t.Fatal(err)
	}
	saved, _ = a.LoadOrCreate(r.Account, initial)
	*now = Get(saved, 3164) + Get(saved, 4164)
	if err = run(a, func(role *storage.Role) error { _, er := e.SongTravel(role, "arriveCity", nil, 0); return er }, false); err != nil {
		t.Fatal(err)
	}
	saved, _ = a.LoadOrCreate(r.Account, initial)
	var tid, n, points int64
	for i, id := range songRankItems {
		if count := Get(saved, Key(13005, id)); count >= 2 {
			tid, n, points = id, 1, songRankPoints[i]
			break
		}
	}
	stockBefore := Get(saved, Key(13005, tid))
	receiptNonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	action := func(role *storage.Role) error {
		_, er := e.SongRankTributeRequest(role, receiptNonce, 17, tid, n)
		return er
	}
	if err = run(a, action, true); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		st := a
		if i%2 == 1 {
			st = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); errs <- run(st, action, false) }()
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	if er := run(a, func(role *storage.Role) error {
		_, er := e.SongRankTributeRequest(role, receiptNonce, 17, tid, 2)
		return er
	}, false); !IsRefusal(er) {
		t.Fatal("fingerprint", er)
	}
	saved, err = a.LoadOrCreate(r.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.activityProgress(saved, SongRankActivityID)
	if err != nil || p.Score != n*points || Get(saved, Key(13005, tid)) != stockBefore-1 {
		t.Fatal("tribute debit/score not atomic", err)
	}
	_, end, _ := e.activityPeriod()
	*now = end
	money := Get(saved, Key(13005, 101000))
	atomicRace(func(role *storage.Role) error {
		_, er := e.GenericActivityQuery(role, nil, SongRankActivityID, "getRankReward", map[string]any{"rankTid": int64(485)})
		return er
	})
	c := open()
	defer c.Close()
	saved, err = c.LoadOrCreate(r.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	p, err = e.activityProgress(saved, SongRankActivityID)
	if err != nil || p.Score != n*points || !p.Claim["rank"] || Get(saved, Key(13005, 101000)) != money+100 || songRankStock(saved) != 6-n || Get(saved, Key(8164, 21)) != 1 {
		t.Fatal("reopen lost committed trip/tribute/reward", err)
	}
	if er := run(c, action, false); er != nil {
		t.Fatal("receipt reopen", er)
	}
	t.Log("real departure -> 16 arrival contenders -> actual curios -> 16 tribute contenders -> score -> 16 rank reward contenders; every stage exactly1 success, injected rollback and third-store reopen passed")
}
