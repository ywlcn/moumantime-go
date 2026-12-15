package game_test

import (
	"encoding/json"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestOtherWonderOwnershipPrivacyAndReload(t *testing.T) {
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
	initial := func() *storage.Role { return user.Initial("wonder-profile-owner") }
	target, err := s.Transaction("wonder-profile-owner", initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(16095, 1), 1)
		p.Set(gameplay.Key(16095, 3), 1)
		p.Set(gameplay.Key(16095, 999999), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := s.LoadOrCreate("wonder-profile-viewer", func() *storage.Role { return user.Initial("wonder-profile-viewer") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	query := func(who *storage.Role, server int64, want bool) any {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: who.Account, RoleID: who.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: "getOtherWonderInfo", Data: map[string]any{"roleId": target.ID, "serverId": server}})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%v %v", out.Response.Code, err)
		}
		return out.Response.Data
	}
	data := query(viewer, gameplay.Get(target, 1061), true)
	encoded, _ := json.Marshal(data)
	if string(encoded) != "[{\"tid\":1},{\"tid\":3}]" {
		t.Fatalf("wrong public snapshot %s", encoded)
	}
	query(viewer, 999, false)
	query(viewer, target.ID/1000000, true)
	privacy := func(key, value any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: target.Account, RoleID: target.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: []any{key, value}})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("privacy %v %v", out.Response.Code, err)
		}
	}
	privacy(3008, true, true)
	query(viewer, gameplay.Get(target, 1061), false)
	query(viewer, target.ID/1000000, false)
	query(target, gameplay.Get(target, 1061), true)
	privacy(103008, 0, false)
	privacy(3008, 2, false)
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.LoadOrCreate(target.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, 3008) != 1 || gameplay.Get(p, gameplay.Key(16095, 1)) != 1 {
		t.Fatal("privacy not durable or ownership changed")
	}
	privacy("3008", false, true)
	query(viewer, gameplay.Get(target, 1061), true)
}
