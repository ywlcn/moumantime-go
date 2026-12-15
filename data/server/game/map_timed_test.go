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

func TestTimedMapRoutesAndCommit(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 16, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func() *storage.Role { return user.Initial("timed-route") }
	var giant int64
	for _, g := range cfg.Tables["Giant"] {
		if g.N("soldier_type") == 1 {
			giant = g.N("tid")
			break
		}
	}
	r, err := s.Transaction("timed-route", initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 51), 1)
		r.Set(gameplay.Key(1022, giant), 1)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(op string, data any, ok bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "mapEvent", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatal(op, out.Response.Code, err)
		}
		return out
	}
	call("triggerTime", map[string]any{"tid": "1"}, false)
	call("triggerTime", map[string]any{"tid": int64(1)}, true)
	call("start", map[string]any{"tid": int64(1001), "arg": []any{giant}}, true)
	call("commit", map[string]any{"tid": int64(1001)}, false)
	now = now.Add(600 * time.Second)
	out := call("commit", map[string]any{"tid": int64(1001)}, true)
	if out.Response.Data.(map[string]any)["award"].(*gameplay.Award).Counts[0] != 5 {
		t.Fatal("missing award")
	}
	call("commit", map[string]any{"tid": int64(1001)}, false)
	call("triggerTime", map[string]any{"tid": int64(1)}, true)
}
