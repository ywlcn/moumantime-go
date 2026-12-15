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

func helperOpinionRole() *storage.Role {
	r := buildRemainingRole()
	r.Set(Key(2004, 102), 1)
	r.Set(Key(2004, 5009), 1)
	r.Set(Key(3020, 101), 1)
	r.Set(Key(3020, 102), 1)
	r.Set(Key(13005, 100001), 0)
	r.Set(Key(13005, 100002), 0)
	return r
}

func TestHelperElapsedTrialClaimPauseAndDaily(t *testing.T) {
	e := buildRemainingEngine(t)
	r := helperOpinionRole()
	start := e.Sec()
	if len(e.Config.Tables["HelperDrop"]) == 0 {
		t.Fatal("helper config not loaded")
	}
	if err := e.StartHelper(r, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, 4076) != 60 || Get(r, 13076) != 1 {
		t.Fatal("first trial")
	}
	e.Now = func() time.Time { return time.Unix(start+30, 0) }
	if err := e.CollectHelper(r); err != nil {
		t.Fatal(err)
	}
	rate := e.Config.Get("Leader", 10).N("collect_rate")
	if Get(r, 3076) != 30 || Get(r, Key(13005, 100001)) != rate*150 || Get(r, Key(13005, 100002)) != rate*150 {
		t.Fatal("elapsed collection yield")
	}
	if Get(r, Key(16076, 110173)) != 2 || Get(r, Key(20076, 110173)) != 2 {
		t.Fatal("drop pending or per-day meter")
	}
	first, err := e.ClaimHelperAward(r)
	if err != nil || len(first.IDs) == 0 || Get(r, Key(13005, 110173)) != 2 {
		t.Fatal("claim", err)
	}
	second, err := e.ClaimHelperAward(r)
	if err != nil || len(second.IDs) != 0 || Get(r, 3076) != 30 {
		t.Fatal("repeat claim minted rewards", err)
	}
	if err := e.StartHelper(r, false); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Unix(start+90, 0) }
	if err := e.CollectHelper(r); err != nil || Get(r, 3076) != 30 {
		t.Fatal("paused collection", err)
	}
	if err := e.StartHelper(r, true); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Unix(start+130, 0) }
	if err := e.CollectHelper(r); err != nil || Get(r, 3076) != 60 || Get(r, 2076) != 0 {
		t.Fatal("trial limit", err)
	}
	if err := e.StartHelper(r, true); !IsRefusal(err) {
		t.Fatal("trial replay", err)
	}
	for n := 0; n < 5; n++ {
		if err := e.HelperWatchAd(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.HelperWatchAd(r); !IsRefusal(err) || Get(r, 4076) != 1560 {
		t.Fatal("ad daily cap", err)
	}
	pending := Get(r, Key(16076, 110173))
	e.Now = func() time.Time { return time.Unix(start+86400, 0) }
	if err := e.HelperOpinionSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 12076) != 0 || Get(r, 4076) != 0 || Get(r, 3076) != 0 || Get(r, 13076) != 1 || Get(r, Key(16076, 110173)) != pending {
		t.Fatal("daily reset lost pending, restored trial, or retained old budget")
	}
}

func TestHelperMonthCardExistingEntitlementAndExpiry(t *testing.T) {
	e := buildRemainingEngine(t)
	r := helperOpinionRole()
	start := e.Sec()
	r.Set(1025, start+10)
	if err := e.StartHelper(r, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, 4076) != 3660 || Get(r, 18076) != 1 {
		t.Fatal("existing month-card budget")
	}
	e.Now = func() time.Time { return time.Unix(start+20, 0) }
	if err := e.CollectHelper(r); err != nil {
		t.Fatal(err)
	}
	rate := e.Config.Get("Leader", 10).N("collect_rate")
	if Get(r, Key(13005, 100001)) != rate*5*30 {
		t.Fatal("card efficiency expiry not split")
	}
	if err := e.CollectHelper(r); err != nil || Get(r, 4076) != 3660 {
		t.Fatal("card time duplicated", err)
	}
}

func TestOpinionOriginalScoreDailyClaimAndGap(t *testing.T) {
	e := buildRemainingEngine(t)
	r := helperOpinionRole()
	start := e.Sec()
	if len(e.Config.Tables["OpinionBuild"]) == 0 {
		t.Fatal("opinion config not loaded")
	}
	score, err := e.CurrentSatisfaction(r)
	if err != nil || score != 55 {
		t.Fatal("original housing formula", score, err)
	}
	if err := e.HelperOpinionSync(r); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ClaimSatisfaction(r, 1); !IsRefusal(err) {
		t.Fatal("same-day unearned claim", err)
	}
	r.Set(Key(2020, 301), 10)
	if err := e.HelperOpinionSync(r); err != nil || Get(r, 4131) != 100 {
		t.Fatal("daily best not recorded", err)
	}
	e.Now = func() time.Time { return time.Unix(start+86400, 0) }
	if err := e.HelperOpinionSync(r); err != nil || Get(r, Key(2131, 1)) != 100 || Get(r, 5131) != 1 {
		t.Fatal("yesterday snapshot", err)
	}
	award, err := e.ClaimSatisfaction(r, 1)
	if err != nil || len(award.IDs) != 4 || Get(r, Key(13005, 101000)) != 10066 || Get(r, 5131) != 0 {
		t.Fatal("tier3 reward", err)
	}
	if replay, err := e.ClaimSatisfaction(r, 1); err != nil || len(replay.IDs) != 0 {
		t.Fatal("repeat daily reward", err)
	}
	if _, err := e.ClaimSatisfaction(r, 2); !IsRefusal(err) {
		t.Fatal("unknown reward selector", err)
	}
	e.Now = func() time.Time { return time.Unix(start+4*86400, 0) }
	if err := e.HelperOpinionSync(r); err != nil || Get(r, 5131) != 0 || Get(r, Key(2131, 1)) != 0 || Get(r, Key(2131, 2)) != 0 {
		t.Fatal("offline gap fabricated yesterday", err)
	}
}

func TestHelperOpinionTransactionConcurrentClaimsAndReopen(t *testing.T) {
	e := buildRemainingEngine(t)
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := helperOpinionRole
	start := e.Sec()
	_, err = s.Transaction("helper-claim", initial, func(r *storage.Role) error { return e.StartHelper(r, true) })
	if err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Unix(start+60, 0) }
	_, err = s.Transaction("helper-claim", initial, e.CollectHelper)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := s.LoadOrCreate("helper-claim", initial)
	pending := Get(r, Key(16076, 110173))
	if pending <= 0 {
		t.Fatal("no pending drops")
	}
	before, _ := json.Marshal(r)
	_, err = s.Transaction("helper-claim", initial, func(r *storage.Role) error {
		if _, err := e.ClaimHelperAward(r); err != nil {
			return err
		}
		return errors.New("injected claim abort")
	})
	if err == nil {
		t.Fatal("rollback injection")
	}
	r, _ = s.LoadOrCreate("helper-claim", initial)
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("failed claim leaked reward")
	}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction("helper-claim", initial, func(r *storage.Role) error { _, err := e.ClaimHelperAward(r); return err })
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	opened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	r, err = opened.LoadOrCreate("helper-claim", nil)
	if err != nil || Get(r, Key(16076, 110173)) != 0 || Get(r, Key(13005, 110173)) != pending {
		t.Fatal("claim race or reopen", err)
	}
}

func TestHelperOpinionMySQLConcurrentClaimAndReopen(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	e := buildRemainingEngine(t)
	a, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	account := fmt.Sprintf("helper-opinion-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := helperOpinionRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}
	start := e.Sec()
	_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(Key(2020, 301), 10); return e.StartHelper(r, true) })
	if err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Unix(start+60, 0) }
	_, err = a.Transaction(account, initial, e.CollectHelper)
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	pending := Get(r, Key(16076, 110173))
	e.Now = func() time.Time { return time.Unix(start+86400, 0) }
	_, err = a.Transaction(account, initial, e.HelperOpinionSync)
	if err != nil {
		t.Fatal(err)
	}
	before, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	beforeBytes, _ := json.Marshal(before)
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.ClaimHelperAward(r); err != nil {
			return err
		}
		if _, err := e.ClaimSatisfaction(r, 1); err != nil {
			return err
		}
		return errors.New("injected helper/opinion SQL abort")
	}); err == nil {
		t.Fatal("SQL abort injection missing")
	}
	after, err := b.LoadOrCreate(account, initial)
	afterBytes, _ := json.Marshal(after)
	if err != nil || string(beforeBytes) != string(afterBytes) {
		t.Fatal("aborted reward transaction leaked", err)
	}
	var wg sync.WaitGroup
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Transaction(account, initial, func(r *storage.Role) error {
				if _, err := e.ClaimHelperAward(r); err != nil {
					return err
				}
				_, err := e.ClaimSatisfaction(r, 1)
				return err
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, Key(13005, 110173)) != pending || Get(r, Key(16076, 110173)) != 0 || Get(r, Key(13005, 101000)) != 10066 || Get(r, 5131) != 0 {
		t.Fatal("dual-handle rewards or reopen", err)
	}
}
