package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func tangExtensionRole(t *testing.T, e *Engine, account string) *storage.Role {
	r := tangMarketTestRole(t, e, account)
	r.Set(Key(1135, 901), 1160)
	r.Set(30135, (e.Sec()+28800)/86400-8)
	r.Set(1025, e.Sec()+1000)
	r.Set(Key(2004, 403), 1)
	if err := e.TangMarketRefresh(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTangMarketExtensionsAdItemDailyAndAutomatic(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := tangExtensionRole(t, e, "tang-extensions")
	if _, err := e.TangMarketExtensions(r, "getAdAward", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketExtensions(r, "watchAllAd", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 9135) != 2 || Get(r, Key(13005, 110247)) != 4 {
		t.Fatal("ad asset mismatch")
	}
	if _, err := e.TangMarketExtensions(r, "getAdAward", 0); !IsRefusal(err) {
		t.Fatal("ad replay")
	}
	before := Get(r, Key(13005, 110245))
	out, err := e.TangMarketExtensions(r, "itemSettle", 2)
	if err != nil {
		t.Fatal(err)
	}
	receipt := out.(*TangMarketSettlement)
	if receipt.Money <= 0 || receipt.People != 10 || Get(r, Key(13005, 110245)) != before+receipt.Money || Get(r, Key(13005, 110247)) != 2 || Get(r, 18135) != 2 {
		t.Fatal("item receipt mismatch", receipt)
	}
	if _, err := e.TangMarketExtensions(r, "itemSettle", 3); !IsRefusal(err) {
		t.Fatal("insufficient items accepted")
	}
	r.Set(1025, 0)
	if _, err := e.TangMarketExtensions(r, "autoUpgradeBuild", 0); !IsRefusal(err) {
		t.Fatal("missing assistant accepted")
	}
	r.Set(1025, now+1000)
	if _, err := e.TangMarketExtensions(r, "autoUpgradeBuild", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketExtensions(r, "autoUpgradeStar", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 27135) == 0 {
		t.Fatal("automatic star unchanged")
	}
	if Get(r, Key(23161, 32)) != now || Get(r, Key(23161, 35)) != now {
		t.Fatal("native assistant report run time missing")
	}
	if _, err := e.TangMarketExtensions(r, "autoUpgradeStar", 0); !IsRefusal(err) {
		t.Fatal("same-day assistant repeated")
	}
	if err := e.unlockMate(r, 103000); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(14023, 103000), 100)
	out, err = e.TangMarketExtensions(r, "autoUpgradeMateArt", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.([]int64)) != 1 || Get(r, 16023) == 0 || Get(r, Key(14023, 103000)) >= 100 {
		t.Fatal("mate art did not consume experience")
	}
	now += 86400
	r.Set(1025, now+1000)
	if _, err := e.TangMarketExtensions(r, "getAdAward", 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 9135) != 1 {
		t.Fatal("daily ad did not reset")
	}
}

func TestTangMarketExtensionsConcurrentItemsAdsRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1900000000, 0) }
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
	account := fmt.Sprintf("tang-extensions-%d", time.Now().UnixNano())
	initial := func() *storage.Role { r := tangExtensionRole(t, e, account); r.Set(Key(13005, 110247), 1); return r }
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("item receipt rollback")
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.TangMarketExtensions(r, "itemSettle", 1); err != nil {
			return err
		}
		return injected
	}); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	r, err := b.LoadOrCreate(account, initial)
	if err != nil || Get(r, 18135) != 0 || Get(r, Key(13005, 110247)) != 1 {
		t.Fatal("rollback leaked", err)
	}
	for _, op := range []string{"itemSettle", "getAdAward"} {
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
				_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.TangMarketExtensions(r, op, 1); return err })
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
		want := 1
		if op == "getAdAward" {
			want = 2
		}
		if success != want {
			t.Fatal("concurrent asset duplication", op, success)
		}
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, 18135) != 1 || Get(r, 9135) != 2 || Get(r, Key(13005, 110247)) != 4 {
		t.Fatal("reopen lost assets", err)
	}
}
