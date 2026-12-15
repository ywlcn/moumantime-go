package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSkyBattleTakeoverConcurrentDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+25*3600, 0)
	e.Now = func() time.Time { return now }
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
	prefix := fmt.Sprintf("sky-takeover-%d", time.Now().UnixNano())
	world := prefix + "world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return &storage.Role{ID: 99001, Account: world, Attributes: map[string]any{}} }}
	accounts := []string{}
	ids := []int64{99011, 99012, 99013}
	for i, id := range ids {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		r := teamPveTestRole(t, e, id, acc)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		makers[acc] = func() *storage.Role { return r }
		accounts = append(accounts, acc)
	}
	teamID := int64(0)
	_, er := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, _, err := e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "createTeam", gameconfig.Row{"activityId": 805, "teamName": "真实接管"})
		if err != nil {
			return err
		}
		teamID = gameconfig.Number(out.(map[string]any)["team"].(map[string]any)["teamId"])
		for i := 1; i < 3; i++ {
			if _, _, err = e.SkyBattleTeamCommand(rs[world], rs[accounts[i]], "applyJoin", gameconfig.Row{"activityId": 805, "teamId": teamID}); err != nil {
				return err
			}
			if _, _, err = e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "agreeJoin", gameconfig.Row{"activityId": 805, "applyPlayerId": ids[i], "agree": true}); err != nil {
				return err
			}
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	now = time.Unix(start+49*3600, 0)
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, acc := range accounts {
			if _, err := e.SkyBattlePresenceCommand(rs[world], rs[acc], "enterRoom", gameconfig.Row{"activityId": 805}); err != nil {
				return err
			}
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	abort := errors.New("rollback controller")
	call := func(s *storage.Store, index int, rollback bool) error {
		_, err := s.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[index]: makers[accounts[index]]}, func(rs map[string]*storage.Role) error {
			_, _, err := e.SkyBattleTakeoverCommand(rs[world], rs[accounts[index]], "takeoverController", gameconfig.Row{"activityId": 805})
			if err != nil {
				return err
			}
			if rollback {
				return abort
			}
			return nil
		})
		return err
	}
	now = now.Add(60 * time.Second)
	if err := call(a, 1, false); !IsRefusal(err) {
		t.Fatal("exact minute accepted", err)
	}
	now = now.Add(time.Second)
	if err := call(a, 1, true); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	raw, _ := b.LoadOrCreate(world, makers[world])
	w, _ := e.skyBattleTeams(raw)
	if w.Teams[teamID].Controller != ids[0] {
		t.Fatal("rollback leaked")
	}
	var wins atomic.Int64
	var winner atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			idx := i%2 + 1
			if err := call(st, idx, false); err == nil {
				wins.Add(1)
				winner.Store(int64(idx))
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("takeover winners", wins.Load())
	}
	c := open()
	defer c.Close()
	fresh, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	w, err = e.skyBattleTeams(fresh)
	if err != nil || w.Teams[teamID].Controller != ids[winner.Load()] {
		t.Fatal("durable controller missing", err)
	}
	_, er = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, _, err := e.SkyBattleSetOrder(rs[world], rs[accounts[0]], 805, 1, ids); !IsRefusal(err) {
			return fmt.Errorf("old controller kept order authority")
		}
		if _, _, err := e.SkyBattleSetOrder(rs[world], rs[accounts[winner.Load()]], 805, 1, ids); err != nil {
			return err
		}
		// Captain retains the explicit original transfer permission even after takeover.
		_, _, err := e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "changeController", gameconfig.Row{"activityId": 805, "targetPlayerId": ids[0]})
		return err
	})
	if er != nil {
		t.Fatal(er)
	}
	if err := call(a, 1, false); !IsRefusal(err) {
		t.Fatal("manual transfer did not reset lease", err)
	}
	now = now.Add(61 * time.Second)
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, err := e.SkyBattlePresenceCommand(rs[world], rs[accounts[1]], "enterRoom", gameconfig.Row{"activityId": 805, "targetTeamId": teamID})
		return err
	})
	if er != nil {
		t.Fatal(er)
	}
	if err := call(a, 1, false); !IsRefusal(err) {
		t.Fatal("spectator stole control", err)
	}
	now = time.Unix(start+7*86400+49*3600, 0)
	if err := call(a, 2, false); !IsRefusal(err) {
		t.Fatal("old-week takeover", err)
	}
}
