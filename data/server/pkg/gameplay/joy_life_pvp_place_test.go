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

func TestJoyLifePVPPlaceDurability(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-place-%d", time.Now().UnixNano())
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
			if _, er := e.JoyLifePracticeCommand(rs[n], "getUserDataForEnterActivity", 814); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": 814}); er != nil {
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
		args["activityId"] = 814
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, events, er = e.JoyLifePVPLifecycleCommand(rs[world], rs[n], rs, op, args)
			return er
		})
		return out, events, er
	}
	for _, n := range names {
		if _, _, er := call(a, n, "enterPvp", gameconfig.Row{}); er != nil {
			t.Fatal(er)
		}
	}
	rollback := errors.New("abort place enter")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, _, er := e.JoyLifePVPLifecycleCommand(rs[world], rs[names[0]], rs, "enterPlace", gameconfig.Row{"activityId": 814, "placeId": 5})
		if er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	w, err := a.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	bk, _ := e.joyPVPBook(w, 1)
	round, _, _, _ := e.joyPVPClock()
	if bk.Rounds[round].Members[base].Place != 0 {
		t.Fatal("rollback leaked")
	}
	var wg sync.WaitGroup
	fail := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, _, er := call(s, names[i%2], "enterPlace", gameconfig.Row{"placeId": 5})
			fail <- er
		}(i)
	}
	wg.Wait()
	close(fail)
	for er := range fail {
		if er != nil {
			t.Fatal(er)
		}
	}
	room, _, err := call(a, names[0], "enterPlace", gameconfig.Row{"placeId": 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(room.(map[string]any)["place"].(map[string]any)["users"].([]any)) != 2 {
		t.Fatal(room)
	}
	position := func(x string) gameconfig.Row {
		return gameconfig.Row{"position": map[string]any{"x": x, "y": "900.00000", "dirX": "1.00000", "dirY": "0.00000", "time": now.UnixMilli()}}
	}
	now = now.Add(time.Second)
	if _, _, err = call(a, names[0], "move", position("751.00000")); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(a, names[0], "move", position("752.00000")); !IsRefusal(err) {
		t.Fatal("same timestamp conflict", err)
	}
	now = now.Add(time.Millisecond)
	if _, _, err = call(a, names[0], "move", position("770.00000")); !IsRefusal(err) {
		t.Fatal("packet-rate speed bypass", err)
	}
	if _, _, err = call(a, names[0], "leavePlace", gameconfig.Row{}); !IsRefusal(err) {
		t.Fatal("leave cooldown", err)
	}
	if _, _, err = call(a, names[0], "leavePvp", gameconfig.Row{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(a, names[0], "enterPvp", gameconfig.Row{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(a, names[0], "enterPlace", gameconfig.Row{"placeId": 6}); !IsRefusal(err) {
		t.Fatal("leave pvp cooldown bypass", err)
	}
	// Same room rejoin after explicit leave is blocked by retained transfer cooldown too.
	now = now.Add(61 * time.Second)
	if _, _, err = call(a, names[0], "enterPlace", gameconfig.Row{"placeId": 5}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(a, names[1], "enterPvp", gameconfig.Row{}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(20 * time.Second)
	if _, _, err = call(a, names[1], "move", position("750.00000")); err != nil {
		t.Fatal(err)
	}
	now = now.Add(11 * time.Second)
	_, events, err := call(a, names[1], "getPlaceInfo", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ev := range events {
		if ev.Kind == 214183 && ev.Subject == base {
			found = true
		}
	}
	if !found {
		t.Fatal("expired peer not removed", events)
	}
	if _, _, err = call(a, names[0], "move", position("750.00000")); !IsRefusal(err) {
		t.Fatal("stale presence move", err)
	}
	c := open()
	defer c.Close()
	out, _, err := call(c, names[0], "enterPvp", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["place"].(map[string]any)["users"].([]any)) != 2 {
		t.Fatal("reconnect lost room", out)
	}
	now = now.Add(31 * time.Second)
	if _, _, err = call(c, names[0], "enterPlace", gameconfig.Row{"placeId": 6}); err != nil {
		t.Fatal(err)
	}
	w, err = c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	old := &JoyLifePVPPlacePush{Engine: e, World: world, Server: 1, Round: round, Audience: base + 4, Event: JoyLifePVPEvent{Subject: base, Place: 5, Kind: 214184}}
	if code, _, er := old.Refresh(w); er != nil || code != 0 {
		t.Fatal("stale join push", code, er)
	}
	now = now.Add(61 * time.Second)
	if _, _, err = call(c, names[0], "enterPlace", gameconfig.Row{"placeId": base%4 + 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(c, names[0], "enterPlace", gameconfig.Row{"placeId": (base%4+1)%4 + 1}); !IsRefusal(err) {
		t.Fatal("enemy home accepted", err)
	}
}
