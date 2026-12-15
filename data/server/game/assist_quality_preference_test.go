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

func TestAssistQualityPreference(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := "assist-quality"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(1093, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v: %v %v", data, out.Response.Code, err)
		}
	}
	for _, raw := range cfg.Get("AssistLearn", 1).A("quality_group") {
		call([]any{12093, raw}, true)
	}
	call([]any{12093, 2}, true)
	call([]any{"12093", 1}, true)
	call([]any{"12093", 2}, true)
	for _, key := range []any{"", "012093", "+12093", "-12093", "12093.0", "1.2093e4", " 12093", "NaN", "9007199254740992", "1093", "112093", "0"} {
		call([]any{key, 1}, false)
	}
	// Numeric spelling cannot bypass a per-field value check or authority.
	call([]any{"12093", 999}, false)
	call([]any{"12093", 1, "1093", 99}, false)
	call([]any{2090, 1}, true)
	call([]any{2090, 0}, true)
	call([]any{2090, 999}, false)
	call([]any{102090, 1}, false)
	call([]any{31051, 1}, false)
	_, err = s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(2004, 116), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call([]any{31051, 1}, true)
	call([]any{31051, 0}, false)
	call([]any{131051, 1}, false)
	for _, data := range []any{[]any{12093, 0}, []any{12093, -1}, []any{12093, 999}, []any{112093, 1}, []any{12093, 1.5}, []any{12093, 1, 1093, 99}} {
		call(data, false)
	}
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, 12093) != 2 || gameplay.Get(p, 1093) != 1 {
		t.Fatal("invalid batch changed state or preference did not persist")
	}
}
