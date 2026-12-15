package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTaiShanTaskProjectionReload(t *testing.T) {
	e := ployTestEngine(t)
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			return storage.OpenConfig(path)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	account := fmt.Sprintf("taishan-task-%d", time.Now().UnixNano())
	init := func() *storage.Role { return &storage.Role{Account: account, ID: 42, Attributes: map[string]any{}} }
	update := func(f func(*storage.Role) error) {
		t.Helper()
		if _, er := s.Transaction(account, init, f); er != nil {
			t.Fatal(er)
		}
	}
	update(func(r *storage.Role) error {
		r.Set(Key(2004, 902), 1)
		r.Set(5001, 29)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(1022, 102001), 1)
		r.Set(Key(13005, e.Config.Constants.N("PVP_FIGHT_COST_ITEM")), 10)
		return nil
	})
	for n := int64(1); n <= 5; n++ {
		update(func(r *storage.Role) error {
			out, er := e.PVPMatches(r, false)
			if er != nil {
				return er
			}
			matches := out.(map[string]any)["list"].([]PVPMatch)
			if _, er = e.PVPFight(r, matches[0].RoleID); er != nil {
				return er
			}
			if Get(r, 10036) != n || Get(r, 6064) != n {
				return fmt.Errorf("counts not projected after fight %d", n)
			}
			before := Get(r, 10036)
			if _, er = e.PVPFight(r, matches[0].RoleID); er == nil {
				return fmt.Errorf("removed opponent accepted")
			}
			if Get(r, 10036) != before {
				return fmt.Errorf("refusal counted")
			}
			return nil
		})
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	update(func(r *storage.Role) error {
		e.PVPDaily(r)
		e.PVPDaily(r)
		if Get(r, 10036) != 5 {
			return fmt.Errorf("relogin counted twice")
		}
		ok, er := e.Check(r, e.Config.Get("ComTask", 10801)["need_con"], 0)
		if er != nil || !ok {
			return fmt.Errorf("story task still blocked: %v", er)
		}
		r.Set(31010, 6)
		r.Set(Key(27010, 10801), 1)
		if er = e.Sync(r); er != nil {
			return er
		}
		if Get(r, Key(27010, 10801)) != 2 {
			return fmt.Errorf("story task not claimable after sync")
		}
		return nil
	})
	// Legacy players retain old Climb attempts, and completed PVP fights are
	// recovered once even when the current day's initialization already ran.
	r := init()
	r.Set(Key(2004, 902), 1)
	r.Set(10036, 2)
	r.Set(6064, 11)
	e.PVPDaily(r)
	e.PVPDaily(r)
	if Get(r, 10036) != 13 {
		t.Fatal("historical attempts lost or duplicated")
	}
	r.Set(6064, 12)
	e.PVPDaily(r)
	if Get(r, 10036) != 14 {
		t.Fatal("subsequent challenge not counted")
	}
}
