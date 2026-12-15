package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func egyptTestEngine(t *testing.T) (*Engine, *time.Time) {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	return &Engine{Config: cfg, Now: func() time.Time { return now }}, &now
}
func egyptTestRole() *storage.Role {
	r := &storage.Role{ID: 1, Attributes: map[string]any{}}
	r.Set(Key(2004, 2040), 1)
	return r
}

func TestEgyptNewPlayerRealProgressionProductionAndAge(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptTestRole()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	finish := func() {
		t.Helper()
		must(e.SetEgyptTaskFull(r))
		a, err := e.FinishEgyptTask(r)
		must(err)
		if len(a.IDs) == 0 {
			t.Fatal("empty task reward")
		}
	}
	must(e.EgyptSync(r))
	if _, err := e.FinishEgyptTask(r); !IsRefusal(err) {
		t.Fatal("forged task completion", err)
	}
	must(e.UnlockEgyptGod(r, 1))
	must(e.UnlockEgyptGod(r, 2))
	for n := 0; n < 5; n++ {
		must(e.CollectEgypt(r))
	}
	finish()
	must(e.UnlockEgyptBuild(r, 801))
	finish()
	summonTo := func(target int64) {
		t.Helper()
		for Get(r, 33113) < target {
			must(e.SummonEgypt(r, []EgyptSummonEntry{{801, 2}}))
			before := Get(r, 33113)
			must(e.SettleEgyptSummons(r, []int64{801}, false))
			if Get(r, 33113) != before {
				t.Fatal("early summon completion")
			}
			*now = now.Add(3 * time.Second)
			must(e.SettleEgyptSummons(r, []int64{801, 801}, false))
			must(e.SettleEgyptSummons(r, []int64{801}, false))
		}
	}
	summonTo(2)
	finish()
	for n := 0; n < 20; n++ {
		must(e.CollectEgypt(r))
	}
	finish()
	summonTo(20)
	finish()
	must(e.UnlockEgyptTech(r, 1))
	finish()
	result, err := e.PrayEgypt(r, 1, false)
	must(err)
	row := result.(map[string]any)["resultList"].([]any)[0].(map[string]any)
	if row["tid"] != int64(40) || row["award"] == nil {
		t.Fatal("first prayer tutorial result", row)
	}
	finish()
	must(e.UnlockEgyptBuild(r, 802))
	finish()
	must(e.LevelEgyptChild(r, 802, false))
	must(e.AddEgyptWorker(r, 802, 5))
	props, err := e.EgyptProps(r, 802)
	must(err)
	if props[415] <= 5 {
		t.Fatal("god skill did not affect real production", props)
	}
	before := Get(r, Key(13005, 122001))
	*now = now.Add(10 * time.Second)
	must(e.EgyptSync(r))
	if got := Get(r, Key(13005, 122001)) - before; got != int64(props[415]*10) {
		t.Fatal("Egypt real elapsed production", got, props[415])
	}
	stable := Get(r, Key(13005, 122001))
	must(e.EgyptSync(r))
	if Get(r, Key(13005, 122001)) != stable {
		t.Fatal("duplicate production settlement")
	}
	must(e.LevelEgyptChild(r, 802, true))
	must(e.AddEgyptWorker(r, 802, 10))
	must(e.LevelEgyptBuild(r, 802))
	summonTo(40)
	finish()
	must(e.UnlockEgyptTech(r, 2))
	finish()
	must(e.UnlockEgyptBuild(r, 803))
	finish()
	must(e.LevelEgyptChild(r, 803, true))
	must(e.AddEgyptWorker(r, 803, 15))
	must(e.LevelEgyptBuild(r, 803))
	finish()
	must(e.LevelEgyptBuild(r, 801))
	finish()
	finish()
	summonTo(80)
	must(e.UnlockEgyptGod(r, 3))
	must(e.LevelEgyptGod(r, 3))
	a, err := e.ClaimEgyptStep(r, []int64{1, 2})
	must(err)
	if len(a.IDs) == 0 {
		t.Fatal("age rewards missing")
	}
	again, err := e.ClaimEgyptStep(r, []int64{1, 2})
	must(err)
	if len(again.IDs) != 0 {
		t.Fatal("duplicate age reward")
	}
	must(e.StepEgypt(r))
	if Get(r, 1113) != 202 {
		t.Fatal("age did not advance")
	}
	encoded, err := json.Marshal(r)
	must(err)
	var loaded storage.Role
	must(json.Unmarshal(encoded, &loaded))
	p1, err := e.EgyptProps(r, 802)
	must(err)
	must(e.EgyptSync(&loaded))
	p2, err := e.EgyptProps(&loaded, 802)
	must(err)
	if !reflect.DeepEqual(p1, p2) {
		t.Fatal("reload stacked or lost Egypt effects")
	}
}

func TestEgyptConcurrentSummonClaimRollbackAndMySQLRecovery(t *testing.T) {
	e, now := egyptTestEngine(t)
	var stores []*storage.Store
	dir := ""
	if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
		for n := 0; n < 2; n++ {
			s, err := storage.OpenConfig(file)
			if err != nil {
				t.Fatal(err)
			}
			stores = append(stores, s)
		}
	} else {
		dir = t.TempDir()
		s, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		stores = []*storage.Store{s, s}
	}
	defer stores[0].Close()
	if stores[0] != stores[1] {
		defer stores[1].Close()
	}
	account := fmt.Sprintf("egypt-race-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptTestRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Set(1113, 201)
		r.Set(10113, 1)
		r.Set(Key(20113, 801), 1)
		r.Set(Key(38113, 801), 38)
		r.Set(33113, 38)
		r.Set(Key(13005, 122001), 100000)
		return r
	}
	race := func(change func(*storage.Role) error, want int) {
		t.Helper()
		var wg sync.WaitGroup
		results := make(chan error, 8)
		for n := 0; n < 8; n++ {
			s := stores[n%2]
			wg.Add(1)
			go func() { defer wg.Done(); _, err := s.Transaction(account, initial, change); results <- err }()
		}
		wg.Wait()
		close(results)
		success := 0
		for err := range results {
			if err == nil {
				success++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if success != want {
			t.Fatal("Egypt race outcomes", success, want)
		}
	}
	race(func(r *storage.Role) error { return e.SummonEgypt(r, []EgyptSummonEntry{{801, 2}}) }, 1)
	*now = now.Add(3 * time.Second)
	race(func(r *storage.Role) error { return e.SettleEgyptSummons(r, []int64{801}, false) }, 8)
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 33113) != 40 || Get(r, Key(38113, 801)) != 40 {
		t.Fatal("settlement replay duplicated people")
	}
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		r.Set(33113, 80)
		r.Set(Key(9113, 1), true)
		r.Set(Key(9113, 2), true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	race(func(r *storage.Role) error { _, err := e.ClaimEgyptStep(r, []int64{2}); return err }, 8)
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 100 || Get(r, Key(13005, 110207)) != 50 {
		t.Fatal("concurrent step claim duplicated reward")
	}
	before, _ := json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.PrayEgypt(r, 1, false); err != nil {
			return err
		}
		return errors.New("Egypt commit abort")
	})
	if err == nil {
		t.Fatal("abort missing")
	}
	// Give exactly one prayer, then abort after a real award and counter mutation.
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error { r.Set(Key(13005, 110207), 100); return nil })
	if err != nil {
		t.Fatal(err)
	}
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ = json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.PrayEgypt(r, 1, false); err != nil {
			return err
		}
		return errors.New("Egypt commit abort after real reward")
	})
	if err == nil || IsRefusal(err) {
		t.Fatal("real prayer did not reach injected commit abort", err)
	}
	var reopened *storage.Store
	if dir != "" {
		reopened, err = storage.New(dir)
	} else {
		reopened, err = storage.OpenConfig(os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"))
	}
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("Egypt rollback/reopen changed cost, prayer rewards or queue")
	}
}

func TestEgyptEveryPrayerOutcomeAndBatchCosts(t *testing.T) {
	e, _ := egyptTestEngine(t)
	r := egyptTestRole()
	r.Set(14113, 3)
	r.Set(Key(13005, 110207), 10000)
	for _, selected := range e.Config.Tables["EgyptGodsPray"] {
		for _, row := range e.Config.Tables["EgyptGodsPray"] {
			row["weight"] = int64(0)
		}
		selected["weight"] = int64(1)
		before := Get(r, Key(13005, 110207))
		result, err := e.PrayEgypt(r, 1, false)
		if err != nil {
			t.Fatal("configured prayer outcome", selected.N("tid"), err)
		}
		out := result.(map[string]any)["resultList"].([]any)[0].(map[string]any)
		if out["tid"] != selected.N("tid") || Get(r, Key(13005, 110207)) != before-100 || Get(r, Key(13005, selected.N("award_item"))) < selected.N("award_count") {
			t.Fatal("prayer award or real debit missing", selected.N("tid"))
		}
	}
	before := Get(r, Key(13005, 110207))
	result, err := e.PrayEgypt(r, 10, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.(map[string]any)["resultList"].([]any)) != 10 || Get(r, Key(13005, 110207)) != before-1000 {
		t.Fatal("batch prayer count/cost")
	}
}
