package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWeekCardTabsReload(t *testing.T) {
	e, now := weekCardTestEngine(t)
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	account := fmt.Sprintf("week-tabs-%d", time.Now().UnixNano())
	init := func() *storage.Role { r := weekCardTestRole(); r.Account = account; return r }
	tx := func(f func(*storage.Role) error, want bool) {
		t.Helper()
		_, er := s.Transaction(account, init, f)
		if (er == nil) != want {
			t.Fatalf("transaction: %v", er)
		}
	}
	fund := func(kind int64) func(*storage.Role) error {
		return func(r *storage.Role) error {
			_, er := e.GenericActivityCommand(r, 810, "getFundsAward", map[string]any{"type": kind})
			return er
		}
	}
	tx(func(r *storage.Role) error { _, er := e.GenericActivityDetail(r, 810); return er }, true)
	tx(fund(3), true)
	tx(fund(3), false)
	tx(fund(0), false)
	tx(func(r *storage.Role) error { return weekCardBuy(e, r, 5) }, true)
	tx(fund(3), true)
	tx(fund(3), false)
	tx(func(r *storage.Role) error {
		r.Set(2064, 5)
		_, er := e.GenericActivityClaim(r, 810, []int64{301, 302, 303}, false)
		return er
	}, true)
	tx(func(r *storage.Role) error { _, er := e.GenericActivityClaim(r, 810, []int64{301}, false); return er }, false)
	tx(fund(0), true)
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	tx(fund(3), false)
	tx(fund(0), false)
	tx(func(r *storage.Role) error {
		p, er := e.activityProgress(r, 810)
		if er != nil {
			return er
		}
		if p.Progress[1002] != 30 || p.Progress[1001] != 1 || Get(r, Key(13005, 101000)) != 36 {
			return fmt.Errorf("persisted rewards/progress incorrect")
		}
		return nil
	}, true)
	tx(func(r *storage.Role) error { return weekCardBuy(e, r, 6) }, true)
	tx(fund(0), true)
	tx(fund(0), false)
	tx(func(r *storage.Role) error {
		if Get(r, Key(13005, 110022)) != 2 {
			return fmt.Errorf("premium token reward missing")
		}
		return nil
	}, true)
	*now = now.Add(24 * time.Hour)
	tx(func(r *storage.Role) error {
		r.Set(2064, 0)
		_, er := e.GenericActivityClaim(r, 810, []int64{301}, false)
		return er
	}, false)
	tx(fund(3), true)
	tx(func(r *storage.Role) error {
		r.Set(2064, 1)
		_, er := e.GenericActivityClaim(r, 810, []int64{301}, false)
		return er
	}, true)
	tx(func(r *storage.Role) error {
		p, er := e.activityProgress(r, 810)
		if er != nil {
			return er
		}
		if p.Progress[1002] != 40 || p.Progress[1001] != 2 {
			return fmt.Errorf("daily reset lost total points")
		}
		return nil
	}, true)
}
