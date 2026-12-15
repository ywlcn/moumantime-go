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

func TestTeamPveRewardsActualChoicesClaimsAndWeek(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	r := teamPveTestRole(t, e, 301, "pve-rewards-unit")
	r.Set(Key(2004, 2040), 1)
	list, err := e.TeamPveRewardCommand(r, "taskRewardList", nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := list.(map[string]any)["rewardList"].([]teamPveRewardTask)
	if len(rows) == 0 || rows[0].Storey != 10 || len(rows[0].AwardData) != 2 {
		t.Fatal("real reward metadata missing", rows)
	}
	selected := rows[0].AwardData[1].Select[0]
	if _, err = e.TeamPveRewardCommand(r, "gainStoreyAward", nil); !IsRefusal(err) {
		t.Fatal("unearned reward", err)
	}
	if _, err = e.TeamPveRewardCommand(r, "reward", gameconfig.Row{"storey": int64(10), "id": int64(999999)}); !IsRefusal(err) {
		t.Fatal("forged choice", err)
	}
	if _, err = e.TeamPveRewardCommand(r, "reward", gameconfig.Row{"storey": int64(10), "id": selected.ID}); err != nil {
		t.Fatal(err)
	}
	r.Set(6301, 10)
	before := Get(r, Key(13005, selected.ID))
	out, err := e.TeamPveRewardCommand(r, "gainStoreyAward", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["award"].(*Award).IDs) != 2 || Get(r, Key(13005, selected.ID)) != before+selected.Count || Get(r, Key(9301, 10)) != 1 {
		t.Fatal("no actual reward delta")
	}
	if _, err = e.TeamPveRewardCommand(r, "gainStoreyAward", nil); !IsRefusal(err) {
		t.Fatal("duplicate milestone", err)
	}
	if _, err = e.TeamPveRewardCommand(r, "boxReward", gameconfig.Row{"tid": int64(10002)}); !IsRefusal(err) {
		t.Fatal("unearned box", err)
	}
	r.Set(6301, 20)
	box, err := e.TeamPveRewardCommand(r, "boxReward", gameconfig.Row{"tid": int64(10002)})
	if err != nil {
		t.Fatal(err)
	}
	if len(box.(map[string]any)["award"].(*Award).IDs) != 1 || Get(r, Key(12301, 10002)) < 1 {
		t.Fatal("box did not award")
	}
	if _, err = e.TeamPveRewardCommand(r, "boxReward", gameconfig.Row{"tid": int64(10002)}); !IsRefusal(err) {
		t.Fatal("duplicate box", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	e.TeamPveDaily(r)
	if Get(r, Key(9301, 10)) != 0 || Get(r, Key(12301, 10002)) != 0 || Get(r, 6301) != 0 {
		t.Fatal("weekly markers not reset")
	}
	if _, err = e.TeamPveRewardCommand(r, "gainStoreyAward", nil); !IsRefusal(err) {
		t.Fatal("new week granted without progress", err)
	}
}

func TestTeamPveRewardsMySQLConcurrentRollbackReopen(t *testing.T) {
	e := teamPveTestEngine(t)
	nonce := time.Now().UnixNano()
	r := teamPveTestRole(t, e, nonce%1000000000+1000, fmt.Sprint("pve-reward-", nonce))
	r.Set(6301, 20)
	r.Set(Key(2004, 2040), 1)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	run := func(s *storage.Store, op string, abort bool) error {
		_, err := s.Transaction(r.Account, func() *storage.Role { return egyptAutoClone(r) }, func(role *storage.Role) error {
			_, err := e.TeamPveRewardCommand(role, op, gameconfig.Row{"tid": int64(10002)})
			if err != nil {
				return err
			}
			if abort {
				return errors.New("injected reward rollback")
			}
			return nil
		})
		return err
	}
	for _, op := range []string{"gainStoreyAward", "boxReward"} {
		if err := run(a, op, true); err == nil || IsRefusal(err) {
			t.Fatal("rollback not reached", op, err)
		}
		ch := make(chan error, 12)
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			s := a
			if i%2 == 1 {
				s = b
			}
			wg.Add(1)
			go func() { defer wg.Done(); ch <- run(s, op, false) }()
		}
		wg.Wait()
		close(ch)
		n := 0
		for err := range ch {
			if err == nil {
				n++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if n != 1 {
			t.Fatal("duplicate award", op, n)
		}
	}
	reopened := open()
	defer reopened.Close()
	saved, err := reopened.LoadOrCreate(r.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	l, err := e.teamPveRewardLedger(saved)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Claimed[10] || !l.Claimed[20] || l.Boxes[10002] < 1 {
		t.Fatal("claim ledger not durable")
	}
	if Get(saved, Key(13005, 169001))+Get(saved, Key(13005, 110271)) != 5 {
		t.Fatal("actual inventory total not exactly 5")
	}
}
