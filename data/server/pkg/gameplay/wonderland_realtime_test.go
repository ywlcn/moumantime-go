package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWonderlandRealtimeDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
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
	s := open()
	defer func() { s.Close() }()
	prefix := fmt.Sprintf("wonder-realtime-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(39001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 170120), 100)
			return r
		}
	}
	tx := func(f func(map[string]*storage.Role) error) error { _, err := s.TransactionMany(makers, f); return err }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var events map[string][]*WonderlandRealtimePush
	capture := func(rs map[string]*storage.Role, op string) error {
		var err error
		events, err = e.WonderlandRealtime(rs[world], rs[accounts[0]], op)
		return err
	}
	check := func(code, want int) any {
		t.Helper()
		var result any
		must(tx(func(rs map[string]*storage.Role) error {
			for _, p := range events[accounts[1]] {
				if p.OpCode == code {
					got, data, err := p.RefreshForRole(e, rs[world], rs[accounts[1]])
					if err != nil {
						return err
					}
					if got != want {
						t.Fatalf("push %d got %d want %d", code, got, want)
					}
					result = data
					return nil
				}
			}
			return fmt.Errorf("missing push %d", code)
		}))
		return result
	}
	must(tx(func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Members: map[int64]UnionMember{}}}}
		for _, a := range accounts {
			r := rs[a]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: a}
		}
		if err := writePrivate(rs[world], "unions", u); err != nil {
			return err
		}
		for _, a := range accounts {
			if _, err := e.WonderlandFoundation(rs[world], rs[a], "enterActivity", 819); err != nil {
				return err
			}
		}
		return capture(rs, "enterActivity")
	}))
	check(28870, 28870)
	check(28929, 28929)
	must(tx(func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		if _, err := e.WonderlandMove(rs[world], r, 819, 1, WonderlandPosition{25, 15}); err != nil {
			return err
		}
		return capture(rs, "move")
	}))
	check(28870, 28870)
	must(tx(func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		if _, _, _, err := e.WonderlandExplore(rs[world], r, 819, WonderlandPosition{25, 14}); err != nil {
			return err
		}
		for _, a := range accounts {
			if _, err := e.WonderlandMove(rs[world], rs[a], 819, 1, WonderlandPosition{25, 14}); err != nil {
				return err
			}
		}
		for _, pos := range []WonderlandPosition{{24, 14}, {26, 14}} {
			if _, _, _, err := e.WonderlandExplore(rs[world], r, 819, pos); err != nil {
				return err
			}
		}
		for _, a := range accounts {
			if _, _, err := e.WonderlandGuardian(rs[world], rs[a], "battleFieldEnter", 819, 1, 1, 0, WonderlandPosition{26, 14}); err != nil {
				return err
			}
		}
		return capture(rs, "battleFieldEnter")
	}))
	check(28883, 28883)
	entered := events
	for i := 0; i < 3; i++ {
		now++
		must(tx(func(rs map[string]*storage.Role) error {
			if _, _, err := e.WonderlandGuardian(rs[world], rs[accounts[0]], "battleFieldOperate", 819, 1, 0, 6, WonderlandPosition{}); err != nil {
				return err
			}
			return capture(rs, "battleFieldOperate")
		}))
		check(28885, 28885)
		if i == 0 {
			attack := events
			events = entered
			check(28883, 28883)
			events = attack
		}
	}
	// A delayed red-dot notification is rebuilt after the actual reward claim.
	self := events[accounts[0]][0]
	must(tx(func(rs map[string]*storage.Role) error {
		code, data, err := self.RefreshForRole(e, rs[world], rs[accounts[0]])
		if err != nil {
			return err
		}
		if code != 28929 || !data.(map[string]any)["helpReward"].(bool) {
			t.Fatal("missing earned finder reward", data)
		}
		return nil
	}))
	err := tx(func(rs map[string]*storage.Role) error {
		if _, err := e.WonderlandHelpReceive(rs[world], rs[accounts[0]], 819, 1, WonderlandPosition{26, 14}, false); err != nil {
			return err
		}
		return errors.New("forced rollback")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	must(tx(func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandHelpReceive(rs[world], rs[accounts[0]], 819, 1, WonderlandPosition{26, 14}, false)
		return err
	}))
	s.Close()
	s = open()
	must(tx(func(rs map[string]*storage.Role) error {
		_, data, err := self.RefreshForRole(e, rs[world], rs[accounts[0]])
		if err == nil && data.(map[string]any)["helpReward"].(bool) {
			t.Fatal("claimed dot restored")
		}
		return err
	}))
	must(tx(func(rs map[string]*storage.Role) error {
		_, _, err := e.WonderlandGuardian(rs[world], rs[accounts[0]], "battleFieldLeave", 819, 0, 0, 0, WonderlandPosition{})
		if err != nil {
			return err
		}
		return capture(rs, "battleFieldLeave")
	}))
	check(28884, 28884)
	must(tx(func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandFoundation(rs[world], rs[accounts[1]], "leaveActivity", 0)
		return err
	}))
	check(28884, 0)
}
