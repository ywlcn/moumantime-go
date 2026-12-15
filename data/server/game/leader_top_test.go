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

func TestTopLevelRoleUsesCommittedSameServerAndStableTie(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, v := range []struct {
		account           string
		id, server, level int64
	}{{"actor", 10, 1, 2}, {"peer", 20, 1, 8}, {"tie", 15, 1, 8}, {"outsider", 5, 2, 900}} {
		_, err := s.Transaction(v.account, func() *storage.Role { return user.Initial(v.account) }, func(r *storage.Role) error { r.ID = v.id; r.Set(1061, v.server); r.Set(5001, v.level); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	out, err := reg.Dispatch(&message.Session{Account: "actor", RoleID: 10, Authenticated: true}, proto.Request{Sequence: 1, Module: "leader", Operation: "getTopLevelRoleId"})
	if err != nil || out.Response.Code != nil || out.Response.Data != int64(15) {
		t.Fatal("top level role", err, out.Response)
	}
}
