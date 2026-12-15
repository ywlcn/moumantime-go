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

func TestMissionChapterAcknowledgement(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := "mission-derived"
	initial := func() *storage.Role { return user.Initial(account) }
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	for _, test := range []struct{ mission, want int64 }{{101, 0}, {199, 0}, {200, 0}, {201, 1}, {601, 5}} {
		r, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(1030, test.mission); p.Set(13030, 999); return e.CombatDerived(p) })
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(r, 13030) != test.want {
			t.Fatalf("mission %d derived mismatch", test.mission)
		}
		for _, value := range []int64{test.want, 999} {
			out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: []any{13030, value}})
			if err != nil || (out.Response.Code == nil) != (value == test.want) {
				t.Fatalf("%d: %v %v", value, out.Response.Code, err)
			}
		}
	}
}
