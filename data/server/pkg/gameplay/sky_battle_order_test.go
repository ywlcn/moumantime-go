package gameplay

import (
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

func TestSkyBattleOrderDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+25*3600, 0)
	e.Now = func() time.Time { return now }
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
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	prefix := fmt.Sprintf("sky-order-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixNano() % 1000000000000 * 10
	accounts := []string{prefix + "-a", prefix + "-b", prefix + "-c"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: base + 99, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		r := teamPveTestRole(t, e, base+int64(i), account)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		makers[account] = func() *storage.Role { return r }
	}
	var teamID int64
	_, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "createTeam", gameconfig.Row{"activityId": 805, "teamName": "顺序队"})
		if er != nil {
			return er
		}
		teamID = out.(map[string]any)["team"].(map[string]any)["teamId"].(int64)
		for i := 1; i < 3; i++ {
			if _, _, er = e.SkyBattleTeamCommand(rs[world], rs[accounts[i]], "applyJoin", gameconfig.Row{"activityId": 805, "teamId": teamID}); er != nil {
				return er
			}
			if _, _, er = e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "agreeJoin", gameconfig.Row{"activityId": 805, "applyPlayerId": base + int64(i), "agree": true}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	forced := errors.New("rollback order")
	set := func(s *storage.Store, actor string, typ int64, order []int64, rollback bool) error {
		_, er := s.TransactionMany(map[string]func() *storage.Role{world: makers[world], actor: makers[actor]}, func(rs map[string]*storage.Role) error {
			_, _, er := e.SkyBattleSetOrder(rs[world], rs[actor], 805, typ, order)
			if er == nil && rollback {
				return forced
			}
			return er
		})
		return er
	}
	want := []int64{base + 2, base, base + 1}
	if err = set(a, accounts[0], 2, want, false); err != nil {
		t.Fatal(err)
	}
	if err = set(a, accounts[1], 2, want, false); !IsRefusal(err) {
		t.Fatal("noncontroller", err)
	}
	if err = set(a, accounts[0], 1, []int64{base, base, base + 1}, false); !IsRefusal(err) {
		t.Fatal("duplicate", err)
	}
	if err = set(a, accounts[0], 1, []int64{base, 0, base + 1}, false); !IsRefusal(err) {
		t.Fatal("omitted", err)
	}
	if err = set(a, accounts[0], 2, []int64{base, base + 1, base + 2}, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- set(s, accounts[0], 1, []int64{base + 1, base + 2, base}, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	check := func(s *storage.Store) {
		_, er := s.TransactionMany(map[string]func() *storage.Role{world: makers[world]}, func(rs map[string]*storage.Role) error {
			w, er := e.skyBattleTeams(rs[world])
			if er != nil {
				return er
			}
			team := w.Teams[teamID]
			if !reflect.DeepEqual(team.DefendOrder, want) || !reflect.DeepEqual(team.AttackOrder, []int64{base + 1, base + 2, base}) {
				return fmt.Errorf("bad orders %+v", team)
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	check(a)
	c := open()
	check(c)
	c.Close()
	// Actual kick removes the departed member from returned slots and allows
	// explicit empty positions; future joins cannot duplicate old members.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "kickout", gameconfig.Row{"activityId": 805, "targetPlayerId": base + 2})
		if er != nil {
			return er
		}
		w, er := e.skyBattleTeams(rs[world])
		if er != nil {
			return er
		}
		slots := skyBattleOrderSlots(w.Teams[teamID], w.Teams[teamID].DefendOrder)
		if !reflect.DeepEqual(slots, []int64{0, base, base + 1}) {
			return fmt.Errorf("departed slot %+v", slots)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = set(a, accounts[0], 2, []int64{base + 1, 0, base}, false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * 24 * time.Hour)
	if err = set(a, accounts[0], 2, []int64{base + 1, 0, base}, false); !IsRefusal(err) {
		t.Fatal("period", err)
	}
}
