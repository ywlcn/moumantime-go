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

func TestJoyLifeCivilPVPAttackDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, er = storage.OpenConfig(c)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	prefix := fmt.Sprintf("joy-attack-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + 4*i
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1), "7001": "治理修士"}}
			r.Set(Key(2004, 5150), true)
			r.Set(Key(2004, 116), true)
			r.Set(5015, 1)
			r.Set(Key(13005, 101000), 10000)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": 816}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	call := func(s *storage.Store, n, op string, args gameconfig.Row) (any, []JoyLifePVPEvent, error) {
		var out any
		var events []JoyLifePVPEvent
		args["activityId"] = 816
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, events, er = e.JoyLifeCivilPVPLifecycleCommand(rs[world], rs[n], rs, op, args)
			return er
		})
		return out, events, er
	}
	for _, n := range names {
		if _, _, er := call(a, n, "enterPvp", gameconfig.Row{}); er != nil {
			t.Fatal(er)
		}
	}

	for _, n := range names {
		if _, _, er := call(a, n, "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
			t.Fatal(er)
		}
	}
	attack := gameconfig.Row{"attackUserId": base + 13}
	get := func() *JoyLifePVPBook {
		w, er := a.LoadOrCreate(world, makers[world])
		if er != nil {
			t.Fatal(er)
		}
		bk, er := e.joyCivilPVPBook(w, 1)
		if er != nil {
			t.Fatal(er)
		}
		return bk
	}
	round, _, _, _ := e.joyCivilPVPClock()
	before := get()
	hp := gameconfig.Number(before.Rounds[round].Members[base+13].Property["hp"])
	rollback := errors.New("abort attack")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, _, er := e.JoyLifeCivilPVPLifecycleCommand(rs[world], rs[names[0]], rs, "attack", gameconfig.Row{"activityId": 816, "attackUserId": base + 13})
		if er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if gameconfig.Number(get().Rounds[round].Members[base+13].Property["hp"]) != hp {
		t.Fatal("rollback leaked")
	}
	if _, _, err = call(a, names[0], "attack", gameconfig.Row{"attackUserId": base + 4}); !IsRefusal(err) {
		t.Fatal("friendly hit", err)
	}

	move := func(x string) {
		now = now.Add(5 * time.Second)
		_, _, er := call(a, names[3], "move", gameconfig.Row{"position": map[string]any{"x": x, "y": "900.00000", "dirX": "0.00000", "dirY": "0.00000", "time": now.UnixMilli()}})
		if er != nil {
			t.Fatal(er)
		}
	}
	move("800.00000")
	move("850.00000")
	if _, _, er := call(a, names[0], "attack", attack); !IsRefusal(er) {
		t.Fatal("range bypass", er)
	}
	move("800.00000")
	move("750.00000")
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			_, _, er := call(st, names[0], "attack", gameconfig.Row{"attackUserId": base + 13})
			results <- er
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for er := range results {
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("concurrent hits", wins)
	}
	after := get().Rounds[round].Members[base+13]
	if gameconfig.Number(after.Property["hp"]) >= hp {
		t.Fatal("no damage")
	}
	var lastEvents []JoyLifePVPEvent
	for gameconfig.Number(after.Property["hp"]) > 0 {
		now = now.Add(time.Second)
		_, lastEvents, err = call(a, names[0], "attack", attack)
		if err != nil {
			t.Fatal(err)
		}
		after = get().Rounds[round].Members[base+13]
	}
	if get().Rounds[round].Members[base].Kills != 1 {
		t.Fatal("kill not recorded")
	}
	if rows := get().Rounds[round].Notices; len(rows) != 1 || gameconfig.Number(rows[0].Data["noticeType"]) != 5 {
		t.Fatal("missing durable kill notice", rows)
	}
	seenNotice := false
	for _, ev := range lastEvents {
		if ev.Kind == 214185 {
			seenNotice = true
			if len(ev.Accounts) != 4 {
				t.Fatal("notice audience", ev)
			}
		}
	}
	if !seenNotice {
		t.Fatal("missing kill broadcast")
	}
	if _, _, er := call(a, names[0], "attack", attack); !IsRefusal(er) {
		t.Fatal("dead target replay accepted", er)
	}
	if len(get().Rounds[round].Notices) != 1 {
		t.Fatal("failed attack broadcast")
	}
	if after.Place != after.Camp || after.ReviveMS != now.UnixMilli()+10000 {
		t.Fatal("death not home", after)
	}
	for _, ev := range lastEvents {
		if ev.Kind == 214182 && len(ev.Accounts) != 1 {
			t.Fatal("private hit audience", ev)
		}
		if ev.Kind == 214188 && len(ev.Accounts) < 2 {
			t.Fatal("missing real observers", ev)
		}
	}
	if _, _, err = call(a, names[3], "enterPlace", gameconfig.Row{"placeId": 5}); !IsRefusal(err) {
		t.Fatal("dead transfer", err)
	}
	if _, _, err = call(a, names[3], "leavePvp", gameconfig.Row{}); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	v, _, err := call(c, names[3], "enterPvp", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.(map[string]any)["noticeList"].(map[string]any)["noticList"].([]any)) != 1 {
		t.Fatal("reopen lost notice history")
	}
	u := v.(map[string]any)["pvpUserData"].(map[string]any)
	if gameconfig.Number(u["property"].(map[string]any)["hp"]) != 0 {
		t.Fatal("relog healed")
	}
	now = now.Add(10 * time.Second)
	v, _, err = call(c, names[3], "enterPlace", gameconfig.Row{"placeId": after.Camp})
	if err != nil {
		t.Fatal(err)
	}
	recovered := get().Rounds[round].Members[base+13]
	if gameconfig.Number(recovered.Property["hp"]) != hp || recovered.ReviveMS != 0 {
		t.Fatal("recovery failed")
	}

	w, er := a.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	for _, ev := range lastEvents {
		if ev.Kind == 214182 {
			push := &JoyLifeCivilPVPPlacePush{Engine: e, World: world, Server: 1, Audience: base + 13, Round: round, Event: ev}
			code, _, er := push.Refresh(w)
			if er != nil || code != 0 {
				t.Fatal("stale death push after recovery", code, er)
			}
		}
	}
	now = now.Add(61 * time.Second)
	if _, _, err = call(c, names[3], "enterPlace", gameconfig.Row{"placeId": 5}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(c, names[0], "attack", attack); !IsRefusal(err) {
		t.Fatal("expired attacker accepted", err)
	}
	t.Log("real four roles, twelve concurrent attackers, atomic damage, rollback, death, reopen and recovery passed")
}
