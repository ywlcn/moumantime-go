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

func weekCardTestEngine(t *testing.T) (*Engine, *time.Time) {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 4, 0, 0, 0, time.UTC)
	return &Engine{Config: cfg, Now: func() time.Time { return now }}, &now
}

func weekCardTestRole() *storage.Role {
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 1009), 1)
	ProjectWeekCardActivity(r, WeekCardActivityDefinition())
	return r
}

func weekCardBuy(e *Engine, r *storage.Role, id int64) error {
	_, err := e.GenericActivityCommand(r, FreeWeekCardActivityID, "buyMall", map[string]any{"mallId": id, "count": int64(1)})
	return err
}

func TestWeekCardFreeMilestonesBoundToRealTransactions(t *testing.T) {
	e, now := weekCardTestEngine(t)
	r := weekCardTestRole()
	if _, err := e.ClaimWeekCardRound(r, 810); !IsRefusal(err) {
		t.Fatal("unearned milestone", err)
	}
	if _, err := e.ClaimWeekCardRound(r, 1); !IsRefusal(err) {
		t.Fatal("unknown original activity", err)
	}
	for _, op := range []string{"clienttrigger", "getFundsAward", "adBuy", "setConditionOptionRewards"} {
		if _, err := e.GenericActivityCommand(r, 810, op, map[string]any{"progress": int64(999)}); !IsRefusal(err) {
			t.Fatal("client qualification bypass", op, err)
		}
	}
	if _, err := e.GenericActivityClaim(r, 810, []int64{1}, false); !IsRefusal(err) {
		t.Fatal("alternate milestone claim bypass", err)
	}
	for _, id := range []int64{1, 2, 3, 4} {
		if err := weekCardBuy(e, r, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := weekCardBuy(e, r, 1); !IsRefusal(err) {
		t.Fatal("daily free repeat", err)
	}
	for n := 0; n < 2; n++ {
		if _, err := e.ClaimWeekCardRound(r, 810); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.ClaimWeekCardRound(r, 810); !IsRefusal(err) {
		t.Fatal("later milestone not yet earned", err)
	}
	for day := 0; day < 3; day++ {
		*now = now.Add(24 * time.Hour)
		if err := weekCardBuy(e, r, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.ClaimWeekCardRound(r, 810); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ClaimWeekCardRound(r, 810); !IsRefusal(err) {
		t.Fatal("final duplicate", err)
	}
	if got := Get(r, Key(13005, 101000)); got != 45 {
		t.Fatal("actual free gift and milestone awards", got)
	}
	detail, err := e.GenericActivityDetail(r, 810)
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err = json.Unmarshal([]byte(detail.(map[string]any)["playerData"].(string)), &p); err != nil {
		t.Fatal(err)
	}
	fund := p["xyFundPlayerDataMsg"].(map[string]any)
	if fund["progressValue"] != float64(7) || fund["progressTarget"] != float64(2147483647) {
		t.Fatal("completed player shape", fund)
	}
	*now = now.Add(4 * 24 * time.Hour)
	if _, err = e.ClaimWeekCardRound(r, 810); !IsRefusal(err) {
		t.Fatal("new week reused old transactions", err)
	}
	if err = weekCardBuy(e, r, 2); err != nil {
		t.Fatal("new week free offer reset", err)
	}
	if _, err = e.ClaimWeekCardRound(r, 810); err != nil {
		t.Fatal("new week milestone reset", err)
	}
}

func TestWeekCardConcurrentFreeCountClaimRollbackAndMySQLRecovery(t *testing.T) {
	e, _ := weekCardTestEngine(t)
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
	account := fmt.Sprintf("free-week-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := weekCardTestRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}
	race := func(change func(*storage.Role) error) {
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
		if success != 1 {
			t.Fatal("free claim/count executed more than once", success)
		}
	}
	race(func(r *storage.Role) error { return weekCardBuy(e, r, 1) })
	race(func(r *storage.Role) error { _, err := e.ClaimWeekCardRound(r, 810); return err })
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if Get(r, Key(13005, 101000)) != 6 {
		t.Fatal("concurrent paid or duplicate reward")
	}
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if err := weekCardBuy(e, r, 2); err != nil {
			return err
		}
		return errors.New("free weekly commit abort")
	})
	if err == nil {
		t.Fatal("injected abort")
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
		t.Fatal("free qualification or award changed on abort/reopen")
	}
}
