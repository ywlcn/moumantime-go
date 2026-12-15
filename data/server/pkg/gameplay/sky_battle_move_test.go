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

func TestSkyBattleMoveConcurrentDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-move-%d", time.Now().UnixNano())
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

	abort := errors.New("rollback movement")
	call := func(st *storage.Store, index int, x, y float64, stamp int64, rollback bool) (any, error) {
		var out any
		_, err := st.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[index]: makers[accounts[index]]}, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, _, er = e.SkyBattleMove(rs[world], rs[accounts[index]], 805, x, y, stamp, false)
			if er != nil {
				return er
			}
			if rollback {
				return abort
			}
			return nil
		})
		return out, err
	}
	now = now.Add(2 * time.Second)
	stamp := now.UnixMilli()
	if _, err := call(a, 1, 360, 800, stamp, false); !IsRefusal(err) {
		t.Fatal("member moved", err)
	}
	if _, err := call(a, 0, 1927, 800, stamp, false); !IsRefusal(err) {
		t.Fatal("out of map", err)
	}
	if _, err := call(a, 0, 1500, 800, stamp, false); !IsRefusal(err) {
		t.Fatal("teleport accepted", err)
	}
	before, _ := a.LoadOrCreate(world, makers[world])
	if _, err := call(a, 0, 750, 800, stamp, true); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	after, _ := b.LoadOrCreate(world, makers[world])
	if string(before.Data[skyBattleMotionKey]) != string(after.Data[skyBattleMotionKey]) {
		t.Fatal("rollback position leaked")
	}
	var wins atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, err := call(st, 0, 750, 800, stamp, false); err == nil {
				wins.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate movement", wins.Load())
	}
	if _, err := call(a, 0, 1251, 800, stamp+1, false); !IsRefusal(err) {
		t.Fatal("client future time refilled budget", err)
	}
	// Repeated packets consume the same finite credit, not an epsilon per message.
	accepted := 0
	for i := 1; i <= 60; i++ {
		if _, err := call(a, 0, 750+float64(i*10), 800, stamp+int64(i), false); err == nil {
			accepted++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if accepted != 40 {
		t.Fatal("per packet speed budget bypass", accepted)
	}
	c := open()
	defer c.Close()
	fresh, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	motion, err := e.skyBattleMotion(fresh)
	if err != nil || motion.Positions[teamID].X != 1150 {
		t.Fatal("durable position", err)
	}
	notice := &SkyBattlePositionNotice{Engine: e, World: world, Room: 1, Team: teamID, Period: start, Recipient: ids[1]}
	presence, _ := e.skyBattlePresence(fresh)
	notice.Room = presence.Players[ids[1]].Room
	code, data, err := notice.Refresh(fresh)
	if err != nil || code != 2760120 || data == nil {
		t.Fatal("same-room notice", err)
	}
	_, er = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, err := e.SkyBattlePresenceCommand(rs[world], rs[accounts[0]], "enterRoom", gameconfig.Row{"activityId": 805})
		if err != nil {
			return err
		}
		my := out.(map[string]any)["myTeam"].(map[string]any)
		if my["posInfo"].(map[string]any)["x"] != float64(1150) {
			return fmt.Errorf("reentry reset position")
		}
		if _, err = e.SkyBattlePresenceCommand(rs[world], rs[accounts[1]], "leave", gameconfig.Row{"activityId": 805}); err != nil {
			return err
		}
		code, _, err := notice.Refresh(rs[world])
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("left-room notice leak")
		}
		_, _, err = e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "changeController", gameconfig.Row{"activityId": 805, "targetPlayerId": ids[2]})
		return err
	})
	if er != nil {
		t.Fatal(er)
	}
	now = now.Add(time.Second)
	if _, err := call(a, 0, 1151, 800, now.UnixMilli(), false); !IsRefusal(err) {
		t.Fatal("old controller moved", err)
	}
	if _, err := call(a, 2, 1200, 800, now.UnixMilli(), false); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+7*86400+49*3600, 0)
	if _, err := call(a, 2, 1201, 800, now.UnixMilli(), false); !IsRefusal(err) {
		t.Fatal("cross-week move", err)
	}
}
