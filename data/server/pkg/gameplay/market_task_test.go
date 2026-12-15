package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMarketListingTaskImmediateRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Unix(1793000000, 0)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	account := fmt.Sprintf("market-task-%d", time.Now().UnixNano())
	init := func() *storage.Role { return &storage.Role{Account: account, ID: 42, Attributes: map[string]any{}} }
	update := func(f func(*storage.Role) error) {
		t.Helper()
		if _, err := s.Transaction(account, init, f); err != nil {
			t.Fatal(err)
		}
	}
	update(func(r *storage.Role) error {
		r.Set(5001, 21)
		r.Set(31010, 6)
		r.Set(Key(2004, 990), 1)
		r.Set(Key(5074, 100002), 1)
		r.Set(Key(13005, 100002), 1000000000)
		r.Set(Key(27010, 10814), 1)
		return e.Sync(r)
	})
	update(func(r *storage.Role) error {
		before := Get(r, Key(13005, 100002))
		if err := e.MarketStock(r, 100002, []int64{1, 2}, []int64{1, 1}); err != nil {
			return err
		}
		if Get(r, 15074) != 2 || Get(r, 31074) != 0 || Get(r, Key(13005, 100002)) >= before {
			return fmt.Errorf("listing not immediately counted with actual debit")
		}
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, Key(27010, 10814)) != 2 {
			return fmt.Errorf("task still blocked before sale")
		}
		return nil
	})
	if _, err := s.Transaction(account, init, func(r *storage.Role) error {
		r.Set(Key(13005, 100002), 0)
		return e.MarketStock(r, 100002, []int64{3}, []int64{1})
	}); err == nil {
		t.Fatal("unfunded listing accepted")
	}
	s.Close()
	s = open()
	update(func(r *storage.Role) error {
		if Get(r, 15074) != 2 || Get(r, Key(2074, 10000203)) != 0 {
			return fmt.Errorf("failed listing leaked or committed counter lost")
		}
		now = now.Add(24 * time.Hour)
		if _, err := e.MarketAward(r); err != nil {
			return err
		}
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, 15074) != 2 || Get(r, 31074) != 2 {
			return fmt.Errorf("sale counted listing twice")
		}
		return nil
	})
}

func TestMarketListingLegacyRecoveryOnce(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 21)
	r.Set(31010, 6)
	r.Set(Key(2004, 990), 1)
	r.Set(Key(5074, 100002), 1)
	r.Set(Key(1074, 100002), e.Sec())
	r.Set(15074, 1) // One genuinely sold tutorial unit from the old build.
	r.Set(Key(27010, 10814), 1)
	r.Set(Key(26010, 10814), 1)
	for _, slot := range []int64{15, 16, 17} {
		key := int64(10000200) + slot
		r.Set(Key(2074, key), 1)
		state(r)[fmt.Sprintf("market:price:%d", key)] = 3780
	}
	for i := 0; i < 3; i++ {
		if err := e.Sync(r); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, 15074) != 4 || Get(r, Key(26010, 10814)) != 1 || Get(r, Key(27010, 10814)) != 2 {
		t.Fatal("legacy listing not recovered exactly once")
	}
	// An unlocked stall without real priced stock is not an action.
	empty := &storage.Role{Attributes: map[string]any{}}
	empty.Set(Key(5074, 100002), 1)
	if err := e.MarketStockCountSync(empty); err != nil {
		t.Fatal(err)
	}
	if Get(empty, 15074) != 0 {
		t.Fatal("fabricated legacy listing")
	}
}
