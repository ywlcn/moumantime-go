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

func TestSkyBattlePresenceDurableActualTeams(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-presence-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixNano() % 1000000000000 * 10
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: base + 99, Account: world, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	for i := 0; i < 9; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		r := teamPveTestRole(t, e, base+int64(i), account)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		makers[account] = func() *storage.Role { return r }
		accounts = append(accounts, account)
	}
	if _, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			if _, _, er := e.SkyBattleTeamCommand(rs[world], rs[account], "createTeam", gameconfig.Row{"activityId": 805, "teamName": fmt.Sprintf("room-team-%d", i)}); er != nil {
				return er
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	forced := errors.New("rollback presence")
	call := func(st *storage.Store, account, op string, args gameconfig.Row, abort bool) (any, error) {
		args["activityId"] = 805
		var out any
		_, err := st.TransactionMany(map[string]func() *storage.Role{world: makers[world], account: makers[account]}, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SkyBattlePresenceCommand(rs[world], rs[account], op, args)
			if er != nil {
				return er
			}
			if abort {
				return forced
			}
			return nil
		})
		return out, err
	}
	if _, err := call(a, accounts[0], "enterRoom", gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("premature entry", err)
	}
	now = time.Unix(start+49*3600, 0)
	if _, err := call(a, accounts[0], "enterRoom", gameconfig.Row{}, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	rolled, err := b.LoadOrCreate(world, makers[world])
	if err != nil || len(rolled.Data[skyBattlePresenceKey]) > 0 {
		t.Fatal("presence rollback failed", err)
	}
	if _, err = call(a, accounts[0], "heartBeat", gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("heartbeat without entry", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			out, er := call(st, accounts[0], "enterRoom", gameconfig.Row{}, false)
			if er != nil {
				errs <- er
				return
			}
			v := out.(map[string]any)
			if v["myTeam"] == nil || len(v["otherTeams"].([]any)) != 7 || v["finished"] != false {
				errs <- fmt.Errorf("invalid room state %v", v)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		t.Error(er)
	}
	out, err := call(a, accounts[0], "enterRoom", gameconfig.Row{}, false)
	if err != nil {
		t.Fatal(err)
	}
	own := out.(map[string]any)["myTeam"].(map[string]any)
	teamID := own["teamBaseInfo"].(map[string]any)["teamId"].(int64)
	// Modify current orders after the immutable room roster was assigned.
	if _, err = a.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[0]: makers[accounts[0]]}, func(rs map[string]*storage.Role) error {
		_, _, er := e.SkyBattleSetOrder(rs[world], rs[accounts[0]], 805, 1, []int64{0, 0, rs[accounts[0]].ID})
		return er
	}); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	out, err = call(c, accounts[0], "enterRoom", gameconfig.Row{}, false)
	if err != nil {
		t.Fatal(err)
	}
	own = out.(map[string]any)["myTeam"].(map[string]any)
	if order := own["teamBaseInfo"].(map[string]any)["attackOrderList"].([]int64); order[0] != 0 || order[2] != base {
		t.Fatal("stale frozen order", order)
	}
	now = now.Add(15 * time.Second)
	hb, err := call(b, accounts[0], "heartBeat", gameconfig.Row{}, false)
	if err != nil || gameconfig.Row(hb.(map[string]any)).N("controllerId") != base || gameconfig.Row(hb.(map[string]any)).N("lastOperationTime") != now.UnixMilli() {
		t.Fatal("heartbeat", hb, err)
	}
	spectate, err := call(a, accounts[8], "enterRoom", gameconfig.Row{"targetTeamId": teamID, "zoneId": 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	view := spectate.(map[string]any)
	if view["myTeam"] != nil || view["spectating"] != true || len(view["otherTeams"].([]any)) != 8 {
		t.Fatal("spectating fabricated self team", view)
	}
	hb, err = call(a, accounts[8], "heartBeat", gameconfig.Row{}, false)
	if err != nil || gameconfig.Row(hb.(map[string]any)).N("controllerId") != 0 {
		t.Fatal("spectator acquired controller", hb, err)
	}
	for i := 0; i < 2; i++ {
		if _, err = call(a, accounts[0], "leave", gameconfig.Row{}, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = call(a, accounts[0], "heartBeat", gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("left presence survived", err)
	}
	if _, err = call(a, accounts[0], "enterRoom", gameconfig.Row{"targetTeamId": 999}, false); !IsRefusal(err) {
		t.Fatal("unknown team", err)
	}
	now = time.Unix(start+4*86400, 0)
	if _, err = call(a, accounts[8], "heartBeat", gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("unimplemented knockout entry", err)
	}
	if _, err = call(a, accounts[8], "leave", gameconfig.Row{}, false); err != nil {
		t.Fatal("cannot leave expired session", err)
	}
	now = time.Unix(start+7*86400+49*3600, 0)
	if _, err = call(a, accounts[8], "heartBeat", gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("presence crossed week", err)
	}
}
