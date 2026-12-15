package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func egyptSoldierRole() *storage.Role {
	r := egyptTestRole()
	r.Set(1113, 207)
	r.Set(Key(9113, 32), true)
	r.Set(Key(13005, 122006), 1000000)
	r.Set(Key(13005, 122004), 1000000)
	return r
}

func TestEgyptSoldierMySQLConcurrentRecruitRollbackAndReopen(t *testing.T) {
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
	if stores[1] != stores[0] {
		defer stores[1].Close()
	}
	account := fmt.Sprintf("egypt-soldier-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptSoldierRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Set(Key(20113, 809), 1)
		r.Set(Key(24113, 5), 501)
		r.Set(Key(38113, 809), 298)
		return r
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for n := 0; n < 8; n++ {
		s := stores[n%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { return e.SummonEgypt(r, []EgyptSummonEntry{{809, 2}}) })
			results <- err
		}()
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
	if success != 1 {
		t.Fatal("soldier camp over-recruited", success)
	}
	*now = now.Add(3 * time.Second)
	for n := 0; n < 8; n++ {
		if _, err := stores[n%2].Transaction(account, initial, func(r *storage.Role) error { return e.SettleEgyptSummons(r, []int64{809}, false) }); err != nil {
			t.Fatal(err)
		}
	}
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(38113, 809)) != 300 || Get(r, Key(36113, 5)) != 2 || Get(r, Key(13005, 122006)) != 976000 || Get(r, Key(13005, 122004)) != 994000 {
		t.Fatal("soldier debits or settlement replay")
	}
	before, _ := json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(9113, 39), true)
		if err := e.UnlockEgyptSoldier(r, 502); err != nil {
			return err
		}
		return errors.New("soldier tier commit abort")
	})
	if err == nil || IsRefusal(err) {
		t.Fatal("tier did not reach abort", err)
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
		t.Fatal("soldier tier/camp changed on abort/reopen")
	}
}

func TestEgyptSoldierRealRecruitCostsStatsAndTier(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptSoldierRole()
	if err := e.UnlockEgyptSoldier(r, 501); !IsRefusal(err) {
		t.Fatal("army before camp", err)
	}
	if err := e.UnlockEgyptBuild(r, 809); err != nil {
		t.Fatal(err)
	}
	if err := e.UnlockEgyptSoldier(r, 503); !IsRefusal(err) {
		t.Fatal("army tier skip", err)
	}
	if err := e.UnlockEgyptSoldier(r, 501); err != nil {
		t.Fatal(err)
	}
	stats, err := e.EgyptSoldierProps(r, 5)
	if err != nil || stats[404] != 60 || stats[407] != 600 || stats[408] != 300 {
		t.Fatal("original camp and unit properties", stats, err)
	}
	if err = e.SummonEgypt(r, []EgyptSummonEntry{{809, 2}}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 122006)) != 976000 || Get(r, Key(13005, 122004)) != 994000 {
		t.Fatal("soldier per-unit costs")
	}
	if err = e.SettleEgyptSummons(r, []int64{809}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(38113, 809)) != 0 {
		t.Fatal("soldiers arrived early")
	}
	*now = now.Add(3 * time.Second)
	if err = e.SettleEgyptSummons(r, nil, true); err != nil {
		t.Fatal(err)
	}
	if err = e.SettleEgyptSummons(r, []int64{809}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(38113, 809)) != 2 || Get(r, Key(36113, 5)) != 2 || Get(r, 33113) != 0 {
		t.Fatal("civilian/soldier count alias or replay")
	}
	before := Get(r, 3113)
	r.Set(Key(9113, 36), true)
	if err = e.EgyptSync(r); err != nil {
		t.Fatal(err)
	}
	boosted, err := e.EgyptSoldierProps(r, 5)
	if err != nil || boosted[404] <= stats[404] || boosted[407] <= stats[407] || Get(r, 3113) <= before {
		t.Fatal("technology did not reach actual soldier power", boosted, err)
	}
	expected := math.Ceil(boosted[408] * boosted[404] * boosted[407] / float64(e.Config.Constants.N("SINGLE_SOLDIER_POWER_RATE")))
	if Get(r, Key(69099, 5)) != int64(expected) {
		t.Fatal("original army power formula")
	}
	r.Set(Key(9113, 39), true)
	if err = e.UnlockEgyptSoldier(r, 502); err != nil {
		t.Fatal(err)
	}
	upgraded, err := e.EgyptSoldierProps(r, 5)
	if err != nil || upgraded[404] <= boosted[404] || Get(r, Key(38113, 809)) != 2 {
		t.Fatal("soldier tier did not preserve actual troops", err)
	}
}
