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
	"time"
)

func TestUnionBossRegisteredClientFlow(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC) }}}
	reg := game.New(ctx).Registry
	a := "boss-route"
	r, err := s.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
		for _, id := range []int64{116, 2031, 2032} {
			r.Set(gameplay.Key(2004, id), 1)
		}
		r.Set(gameplay.Key(13005, 101000), 1000)
		r.Set(5015, 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sess := &message.Session{Account: a, RoleID: r.ID, Authenticated: true}
	call := func(mod, op string, data any, success bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s.%s err=%v code=%v", mod, op, err, out.Response.Code)
		}
		return out
	}
	call("union", "create", map[string]any{"name": "抗击验收", "flag": uint8(1), "declare": "并肩作战", "randAdd": false}, true)
	call("unionBoss", "getBoxAwardList", nil, true)
	call("unionBoss", "getBoxAwardInfo", map[string]any{"stageTid": uint8(2)}, false)
	call("unionBoss", "gainBoxAward", map[string]any{"stageTid": uint8(2), "index": uint8(1)}, false)
	out := call("unionBoss", "fight", nil, true)
	v := out.Response.Data.(map[string]any)["result"].(map[string]any)
	if v["type"] != 5 || v["damage"].(int64) <= 0 {
		t.Fatal("invalid client battle result")
	}
	call("unionBoss", "fight", nil, false)
	out = call("record", "getRecord", map[string]any{"type": uint8(16)}, true)
	records := out.Response.Data.([]any)
	if len(records) != 1 || records[0].(map[string]any)["roleId"] != r.ID {
		t.Fatal("fight record missing")
	}
	call("unionBoss", "getBoxAwardList", nil, true) // expected refusal did not poison session
}
