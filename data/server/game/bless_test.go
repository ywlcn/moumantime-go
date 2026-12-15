package game_test

import (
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

func TestBlessMutualAtomicReplayAndHeartbeat(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	ctx := &message.Context{Store: store, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}}
	reg := game.New(ctx).Registry
	makeRole := func(account string) *message.Session {
		r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 961), 1); return ctx.Engine.Sync(r) })
		if err != nil {
			t.Fatal(err)
		}
		return &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	}
	a, b := makeRole("bless-sender"), makeRole("bless-recipient")
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := reg.Dispatch(a, proto.Request{Sequence: 1, Module: "bless", Operation: "bless", Data: map[string]any{"targetId": b.RoleID}})
			if err != nil {
				t.Error(err)
			}
			if err == nil && out.Response.Code == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatal("duplicate concurrent blessing committed", success)
	}
	load := func(s *message.Session) *storage.Role {
		r, err := store.LoadOrCreate(s.Account, func() *storage.Role { return user.Initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if gameplay.Get(load(a), gameplay.Key(11067, b.RoleID)) != 1 || gameplay.Get(load(b), gameplay.Key(12067, a.RoleID)) != 1 || gameplay.Get(load(b), 1067) != 1 {
		t.Fatal("two-party state mismatch")
	}
	changed, err := reg.PollChanges(b)
	if err != nil || len(changed) == 0 {
		t.Fatal("recipient not notified", err)
	}
	changed, err = reg.PollChanges(b)
	if err != nil || len(changed) != 0 {
		t.Fatal("notification repeated", err)
	}
	result, err := reg.Dispatch(b, proto.Request{Sequence: 2, Module: "record", Operation: "getRecord", Data: map[string]any{"type": int64(6)}})
	if err != nil || result.Response.Code != nil {
		t.Fatal(err, result.Response.Code)
	}
	rows := result.Response.Data.([]gameplay.BlessRecord)
	if len(rows) != 1 || rows[0].RoleID != a.RoleID {
		t.Fatal("blessing history missing")
	}
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = store
	out, err := reg.Dispatch(a, proto.Request{Sequence: 3, Module: "bless", Operation: "bless", Data: map[string]any{"targetId": b.RoleID}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("restart replay accepted", err)
	}
	now = now.Add(24 * time.Hour)
	out, err = reg.Dispatch(a, proto.Request{Sequence: 4, Module: "bless", Operation: "bless", Data: map[string]any{"targetId": b.RoleID}})
	if err != nil || out.Response.Code != nil {
		t.Fatal("cross-day blessing refused", err, out.Response.Code)
	}
	if gameplay.Get(load(b), 1067) != 2 || gameplay.Get(load(b), 8067) != 1 {
		t.Fatal("cross-day experience wrong")
	}
	cache, err := reg.Dispatch(a, proto.Request{Sequence: 5, Module: "cache", Operation: "getRole", Data: map[string]any{"ids": []any{b.RoleID, int64(999)}, "vsn": []any{int64(0), int64(0)}}})
	if err != nil || cache.Response.Code != nil {
		t.Fatal("role cache failed", err, cache.Response.Code)
	}
	data := cache.Response.Data.(map[string]any)
	profiles := data["caches"].([]any)
	if len(profiles) != 1 || len(data["fail"].([]int64)) != 1 {
		t.Fatal("cache lookup mismatch", data)
	}
	profile := profiles[0].(map[string]any)
	if profile["roleId"] != b.RoleID || profile["blessLv"] != int64(1) {
		t.Fatal("cache blessing state incorrect", profile)
	}
	if _, ok := profile["account"]; ok {
		t.Fatal("private account exposed")
	}
}
