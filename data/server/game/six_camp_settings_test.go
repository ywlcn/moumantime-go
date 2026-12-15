package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestSixCampSettingsActualHooksConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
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
	stamp := time.Now().UnixNano()
	acc := fmt.Sprintf("six-camp-settings-%d", stamp)
	server := stamp%1000000000000 + 1000000
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func() *storage.Role { return user.Initial(acc) }
	actor, err := a.Transaction(acc, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 1034), true); r.Set(1061, server); return nil })
	if err != nil {
		t.Fatal(err)
	}
	registries := []*message.Registry{game.New(&message.Context{Store: a, Engine: e, Initialize: user.Initial}).Registry, game.New(&message.Context{Store: b, Engine: e, Initialize: user.Initial}).Registry}
	call := func(reg *message.Registry, mod, op string, data any, want bool) message.Result {
		t.Helper()
		out, er := reg.Dispatch(&message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if er != nil || (out.Response.Code == nil) != want {
			t.Errorf("%s.%s: code=%v error=%v", mod, op, out.Response.Code, er)
		}
		return out
	}
	// The first valid preference must not commit when a later field is invalid.
	call(registries[0], "role", "updateDt", []any{76147, true, gameplay.Key(63147, 813), true}, false)
	rolled, err := b.LoadOrCreate(acc, initial)
	if err != nil || gameplay.Get(rolled, 76147) != 0 {
		t.Fatal("invalid batch committed prefix", err)
	}
	for _, data := range []any{[]any{76147, 2}, []any{76147, false}, []any{176147, true}, []any{gameplay.Key(63147, 813), true}, []any{gameplay.Key(63147, 812), 1.5}} {
		call(registries[0], "role", "updateDt", data, false)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			call(registries[i%2], "role", "updateDt", []any{76147, true, gameplay.Key(63147, 812), true}, true)
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(acc, initial)
	if err != nil || gameplay.Get(saved, 76147) != 1 || gameplay.Get(saved, gameplay.Key(63147, 812)) != 1 {
		t.Fatal("display ack not durable", err)
	}
	call(registries[0], "activity", "getUnionRechargeNameList", map[string]any{"activityId": 812}, true)
	call(registries[0], "chat", "send", map[string]any{"roomId": "3-812", "content": "六国隔离验证", "contentType": 1}, true)
	out := call(registries[1], "chat", "pull", map[string]any{"roomId": "3-812"}, true)
	if len(out.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 1 {
		t.Fatal("actual activity chat message missing")
	}
	for _, wire := range []string{"3-813", "3-812,1", "3-0812", "3-812-"} {
		call(registries[0], "chat", "pull", map[string]any{"roomId": wire}, false)
	}
	_, err = c.Transaction(acc, initial, func(r *storage.Role) error { r.Set(1061, server+1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	out = call(registries[1], "chat", "pull", map[string]any{"roomId": "3-812"}, true)
	if len(out.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 0 {
		t.Fatal("activity chat crossed servers")
	}
	_, err = c.Transaction(acc, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 1034), false); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call(registries[0], "role", "updateDt", []any{76147, true}, false)
	call(registries[0], "activity", "getUnionRechargeNameList", map[string]any{"activityId": 812}, false)
	call(registries[0], "chat", "pull", map[string]any{"roomId": "3-812"}, false)
}
