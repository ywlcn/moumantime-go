package user

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestLoginUsesConfiguredInitializerWhenRoleMissing(t *testing.T) {
	id, err := serveridentity.New(7, 9, []int64{7, 8})
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := InitialWithIdentity("new-server-role", id)
	ctx := &message.Context{Store: s, Initialize: func(a string) *storage.Role { return InitialWithIdentity(a, id) }, ValidateTicket: func(token string, n int64) (string, bool) {
		return initial.Account, token == "fixture" && n == initial.ID
	}}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	out, err := reg.Dispatch(&message.Session{}, proto.Request{Sequence: 1, Module: "user", Operation: "login", Data: map[string]any{"playerId": initial.ID, "token": "fixture"}})
	if err != nil || out.Response.Code != nil {
		t.Fatal(err, out.Response.Code)
	}
	r, err := s.LoadOrCreate(initial.Account, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 1061) != 7 || gameplay.Get(Initial("default"), 1061) != 1 {
		t.Fatal("initializer identity mismatch")
	}
}
