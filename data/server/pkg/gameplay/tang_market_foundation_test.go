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

func tangMarketTestRole(t *testing.T, e *Engine, account string) *storage.Role {
	t.Helper()
	r := &storage.Role{ID: time.Now().UnixNano()%1000000000 + 1000, Account: account, Attributes: map[string]any{}, State: map[string]int64{}}
	r.Set(Key(2004, 3150), 1)
	if err := e.Grant(r, NewAward(), 110245, 10000); err != nil {
		t.Fatal(err)
	}
	if err := e.TangMarketRefresh(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTangMarketFoundationFractionalRatesAndHandSettlement(t *testing.T) {
	// Shared fixtures are also checked by the original getProfitPerHour consumer.
	cases := []struct {
		effects map[int64]int64
		money   int64
	}{
		{map[int64]int64{6100: 120, 6104: 2, 6106: 5, 6109: 500}, 361},
		{map[int64]int64{6100: 121, 6101: 5, 6104: 3, 6105: 250, 6106: 333, 6109: 111}, 675},
	}
	for _, c := range cases {
		_, money, err := tangMarketEffectRates(c.effects)
		if err != nil || money != c.money {
			t.Fatalf("fractional profit %d want %d: %v", money, c.money, err)
		}
	}
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := tangMarketTestRole(t, e, "tang-hand-only")
	if _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
		t.Fatal(err)
	}
	if err := e.unlockMate(r, 103000); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketAppoint(r, []int64{9011}, []int64{103000}); err != nil {
		t.Fatal(err)
	}
	r.Set(26135, now-100)
	r.Set(Key(15135, 103000), 7)
	if _, err := e.TangMarketFoundation(r, "settle", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 25135) != 1 || Get(r, 26135) != now || Get(r, Key(14023, 103000)) != 7 {
		t.Fatal("XP-only manual receipt lost")
	}
	now++
	if _, err := e.TangMarketAppoint(r, []int64{9011}, []int64{0}); err != nil {
		t.Fatal(err)
	}
	if Get(r, 25135) != 1 || Get(r, 26135) != now-1 {
		t.Fatal("automatic appointment reset hand receipt")
	}
}
func TestTangMarketFoundationRealRatesOldRateAccrualAndCap(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := tangMarketTestRole(t, e, "tang-rates")
	if _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
		t.Fatal(err)
	}
	people, profit, err := e.tangMarketRates(r, 901)
	if err != nil || people != 120 || profit != 120 {
		t.Fatal("native base rate", people, profit, err)
	}
	now += 3600
	if _, err = e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(16135, 901)) != 120 {
		t.Fatal("upgrade repriced old income")
	}
	now += 3600
	out, err := e.TangMarketFoundation(r, "settle", 0)
	if err != nil {
		t.Fatal(err)
	}
	x := out.(*TangMarketSettlement)
	if x.Money != 361 || x.People != 240 || Get(r, Key(13005, 110245)) != 10000-100+361 {
		t.Fatal("actual upgrade and income mismatch", x)
	}
	if _, err = e.TangMarketFoundation(r, "settle", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 25135) != 1 {
		t.Fatal("zero-income replay counted as hand settlement")
	}
	now += 80 * 3600
	if _, err = e.TangMarketFoundation(r, "preSettle", 0); err != nil {
		t.Fatal(err)
	}
	capIncome := Get(r, Key(16135, 901))
	if capIncome != 241*72 {
		t.Fatal("offline cap wrong", capIncome)
	}
	now += 3600
	if _, err = e.TangMarketFoundation(r, "preSettle", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(16135, 901)) != capIncome {
		t.Fatal("repeated preview bypassed cap")
	}
}
func TestTangMarketFoundationMateOwnershipExperienceAndStarEffects(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := tangMarketTestRole(t, e, "tang-mates")
	if _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if _, err := e.TangMarketAppoint(r, []int64{9011}, []int64{103000}); !IsRefusal(err) {
		t.Fatal("unowned appointee accepted", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed income")
	}
	if err := e.unlockMate(r, 103000); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketAppoint(r, []int64{9011}, []int64{103000}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketFoundation(r, "guideSettle", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(16135, 901)) != 500 || Get(r, Key(15135, 103000)) != 1000 {
		t.Fatal("configured guide pending rewards missing")
	}
	if _, err := e.TangMarketFoundation(r, "guideSettle", 0); !IsRefusal(err) {
		t.Fatal("guide replay accepted", err)
	}
	now += 3600
	out, err := e.TangMarketFoundation(r, "settle", 0)
	if err != nil {
		t.Fatal(err)
	}
	x := out.(*TangMarketSettlement)
	if len(x.MateInfoL) != 1 || x.MateInfoL[0].Count <= 0 || Get(r, Key(14023, 103000)) != x.MateInfoL[0].Count {
		t.Fatal("actual usable mate experience missing", x)
	}
	for Get(r, Key(1135, 901)) < 5 {
		if _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
			t.Fatal(err)
		}
	}
	power, _ := e.TangMarketPower(r)
	if _, err := e.TangMarketFoundation(r, "upgradeStar", 0); err != nil {
		t.Fatal(err)
	}
	next, _ := e.TangMarketPower(r)
	if Get(r, 27135) != 1 || next-power != 100 {
		t.Fatal("star power not applied", power, next)
	}
	if _, err := e.TangMarketAppoint(r, []int64{9011}, []int64{0}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(33135, 9011)) != 0 || Get(r, Key(34135, 103000)) != 0 {
		t.Fatal("cancel retained mate")
	}
}
func TestTangMarketFoundationConcurrentUpgradeSettlementRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	account := fmt.Sprintf("tang-real-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := tangMarketTestRole(t, e, account)
		if _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
			t.Fatal(err)
		}
		r.Set(Key(13005, 110245), 100)
		return r
	}
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); return err })
			results <- err
		}(i)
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
		t.Fatal("double spend", success)
	}
	now += 3600
	r, _ := b.LoadOrCreate(account, initial)
	before, _ := json.Marshal(r)
	injected := errors.New("after income grant")
	_, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.TangMarketFoundation(r, "settle", 0); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	r, _ = b.LoadOrCreate(account, initial)
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("failed income commit leaked")
	}
	results = make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.TangMarketFoundation(r, "settle", 0); return err })
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	reopened := open()
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil || Get(r, Key(1135, 901)) != 2 || Get(r, Key(13005, 110245)) != 241 || Get(r, 25135) != 1 {
		t.Fatal("income duplicated or lost", err)
	}
}
