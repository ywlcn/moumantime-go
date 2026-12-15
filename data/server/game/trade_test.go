package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestTradeRegisteredResponsesAndPreference(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}
	reg := game.New(ctx).Registry
	account := "trade-route"
	r, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 998), true)
		r.Set(gameplay.Key(1126, 1), true)
		r.Set(gameplay.Key(3126, 1), 10004)
		r.Set(gameplay.Key(13005, 110131), 2)
		r.Set(gameplay.Key(13005, 110178), 3)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sess := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call := func(module, op string, data any, ok bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s.%s success=%v err=%v code=%v", module, op, ok, err, out.Response.Code)
		}
		return out
	}
	call("trade", "getcoin", nil, true)
	call("mods", "unlock", map[string]any{"modTid": int64(998)}, true)
	call("mods", "unlock", map[string]any{"modTid": "998"}, false)
	call("mods", "unlock", map[string]any{"modTid": int64(-1)}, false)
	call("mods", "unlock", map[string]any{"modTid": int64(168)}, false)
	call("item", "recoverItem", map[string]any{"tid": int64(101046)}, true)
	call("item", "recoverItem", map[string]any{"tid": int64(101058)}, true)
	call("item", "recoverItem", map[string]any{"tid": int64(101000)}, false)
	call("trade", "instantGrant", map[string]any{"type": uint8(1), "count": uint8(1)}, true)
	call("trade", "instantGrant", map[string]any{"type": "1", "count": uint8(1)}, false)
	call("trade", "instantGrant", map[string]any{"type": uint8(1), "count": int64(-1)}, false)
	call("trade", "stashWorkCard", map[string]any{"count": uint8(2)}, true)
	call("trade", "setAutoUseWorkCard", map[string]any{"enable": true}, true)
	call("trade", "getUseWorkCardRecord", nil, true)
	call("trade", "backStashWorkCard", map[string]any{"count": uint8(2)}, true)
	call("role", "updateDt", []any{int64(49126), true}, true)
	call("role", "updateDt", []any{gameplay.Key(49126, 1), true}, false)
	call("role", "updateDt", []any{int64(49126), int64(2)}, false)
	r, err = s.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(r, 49126) != 1 || gameplay.Get(r, gameplay.Key(13005, 110131)) != 1 {
		t.Fatal("trade preference/assets persistence", err)
	}
	call("trade", "trade", nil, true)
	call("trade", "settleAward", nil, false)
	call("trade", "getcoin", nil, true)
}
