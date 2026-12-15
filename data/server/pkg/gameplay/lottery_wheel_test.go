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

func TestLotteryWheelConcurrentRollback(t *testing.T) {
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
	account := fmt.Sprintf("wheel-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91601, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 8023), true)
		r.Set(Key(13005, 101000), 10000)
		return r
	}
	tx := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	if err = tx(a, func(r *storage.Role) error {
		_, er := e.LotteryWheel(r, "draw", map[string]int64{"times": 1})
		return er
	}); !IsRefusal(err) {
		t.Fatal("wish required", err)
	}
	if err = tx(a, func(r *storage.Role) error {
		_, er := e.LotteryWheel(r, "setWish", map[string]int64{"wishIndex": 2})
		return er
	}); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	args := map[string]int64{"times": 10, "drawItemType": 0}
	run := func(r *storage.Role) error {
		_, er := e.LimitedReceipt(r, nonce, 1, "lotteryWheel.draw", args, func(c *storage.Role) (any, error) { return e.LotteryWheel(c, "draw", args) })
		return er
	}
	abort := errors.New("rollback")
	if err = tx(a, func(r *storage.Role) error {
		if er := run(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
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
			if er := tx(s, run); er != nil {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, err := e.lotteryWheelState(r)
	if err != nil || st.Count != 10 || st.Daily != 10 || st.Wish != 2 {
		t.Fatalf("state %+v %v", st, err)
	}
	// Reconstruct exact committed awards from the persisted receipt; random draws
	// need not be rerun to prove a single debit and exact-once award effects.
	out, err := e.LimitedReceipt(r, nonce, 1, "lotteryWheel.draw", args, func(*storage.Role) (any, error) { t.Fatal("replay executed"); return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	award := out.(map[string]any)["award"].(map[string]any)
	ids := award["ids"].([]any)
	counts := award["counts"].([]any)
	expected := map[int64]int64{Key(13005, 101000): 9910}
	for i, id := range ids {
		expected[int64(id.(float64))] += int64(counts[i].(float64))
	}
	for key, value := range expected {
		if Get(r, key) != value {
			t.Fatalf("asset %d=%d want%d", key, Get(r, key), value)
		}
	}
	for _, bad := range []map[string]int64{{"times": 2}, {"times": 1, "drawItemType": 2}, {"times": 0}} {
		if err = tx(a, func(r *storage.Role) error { _, er := e.LotteryWheel(r, "draw", bad); return er }); !IsRefusal(err) {
			t.Fatal("invalid draw accepted", bad, err)
		}
	}
	if err = tx(a, func(r *storage.Role) error {
		for i := 0; i < 9; i++ {
			if _, er := e.LotteryWheel(r, "draw", args); er != nil {
				return er
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = tx(a, func(r *storage.Role) error { _, er := e.LotteryWheel(r, "draw", args); return er }); !IsRefusal(err) {
		t.Fatal("daily cap", err)
	}
	now = now.Add(24 * time.Hour)
	if err = tx(a, e.LotteryWheelProject); err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 5327) != 0 || Get(r, Key(2327, 849)) != 100 {
		t.Fatal("day reset")
	}
	now = now.Add(6 * 24 * time.Hour)
	if err = tx(a, e.LotteryWheelProject); err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1327, 849)) != 0 || Get(r, Key(2327, 849)) != 0 {
		t.Fatal("period reset")
	}
}
