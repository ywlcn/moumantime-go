package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFeastShopAndAnniversaryReload(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Now()
	e.Now = func() time.Time { return now }
	begin, end, _ := e.activityPeriod()
	now = time.Unix(begin+100, 0)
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
	account := fmt.Sprintf("feast-shop-fund-%d", time.Now().UnixNano())
	init := func() *storage.Role { return &storage.Role{Account: account, Attributes: map[string]any{}} }
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		r.Set(801302004, 1)
		r.Set(503102004, 1)
		r.Set(5001, 17)
		r.Set(Key(13005, 172403), 2000)
		r.Set(Key(13005, 101000), 1000)
		for id, want := range map[int64]int{854: 3, 808: 3} {
			d, er := e.GenericActivityDetail(r, id)
			if er != nil {
				return er
			}
			found := 0
			for _, raw := range d.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mallConfig"].([]any) {
				row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
				if row["shopType"] == 319 || row["shopType"] == 310 || row["shopType"] == 311 || row["shopType"] == 312 {
					found++
				}
			}
			if found != want {
				return fmt.Errorf("native catalog %d: %d", id, found)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	buy := func(id, mid, count int64, success bool) {
		t.Helper()
		_, er := s.Transaction(account, init, func(r *storage.Role) error {
			_, er := e.GenericActivityCommand(r, id, "buyMall", map[string]any{"mallId": mid, "count": count})
			return er
		})
		if (er == nil) != success {
			t.Fatalf("buy %d/%d: %v", id, mid, er)
		}
	}
	buy(854, 5, 20, true)
	buy(854, 5, 1, false)
	buy(854, 6, 1, true)
	buy(854, 7, 1, true)
	buy(808, 3, 1, false)
	buy(808, 4, 1, true)
	buy(808, 3, 1, true)
	buy(808, 1, 1, false)
	buy(808, 3, 1, false)
	_, err = s.Transaction(account, init, func(r *storage.Role) error { _, er := e.GenericActivityClaim(r, 808, []int64{3}, false); return er })
	if err == nil {
		t.Fatal("level bypassed day condition")
	}
	now = time.Unix(begin+4*86400+100, 0)
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		_, er := e.GenericActivityCommand(r, 808, "getFundsAward", map[string]any{})
		return er
	})
	// Earlier optional tiers need a selection; claim the fixed fifth-day row directly.
	if err == nil {
		t.Fatal("unselected optional rewards unexpectedly granted")
	}
	_, err = s.Transaction(account, init, func(r *storage.Role) error { _, er := e.GenericActivityClaim(r, 808, []int64{3}, true); return er })
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.LoadOrCreate(account, init)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 172403)) != 1450 || Get(r, Key(13005, 101000)) != 961 || Get(r, Key(13005, 110130)) != 2 || Get(r, Key(13005, 122383)) != 0 {
		t.Fatal("balances not persisted")
	}
	buy(854, 5, 1, false)
	buy(808, 3, 1, false)
	_, err = s.Transaction(account, init, func(r *storage.Role) error { _, er := e.GenericActivityClaim(r, 808, []int64{3}, true); return er })
	if err == nil {
		t.Fatal("claimed reward granted again after reload")
	}
	now = time.Unix(end+1, 0)
	buy(854, 6, 1, true)
	buy(854, 4, 1, false)
	// The period limit remains enforced during the settlement display day.
	buy(854, 7, 5, false)
}
