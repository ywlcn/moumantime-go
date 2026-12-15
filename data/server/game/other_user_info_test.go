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

func TestOtherUserInfoCurrentProfileIsolation(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := "public-user-owner"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(13005, 100000), 123)
		p.Set(gameplay.Key(13005, 100021), 456)
		p.Set(1030, 202)
		p.Set(gameplay.Key(1012, 101), 1)
		p.Set(gameplay.Key(1012, 999999), 1)
		p.Set(gameplay.Key(2004, 157), 1)
		p.Set(3008, 1)
		p.Set(gameplay.Key(1071, 115001), 1)
		p.Set(gameplay.Key(1022, 102001), 1)
		p.Set(gameplay.Key(2022, 102001), 1)
		p.Set(gameplay.Key(1071, 999999), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	query := func(data any, want bool) map[string]any {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: "public-user-viewer", RoleID: 99, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: "getOtherUserInfo", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("query %v %v", out.Response.Code, err)
		}
		if !want {
			return nil
		}
		return out.Response.Data.(map[string]any)
	}
	d := query(map[string]any{"roleId": r.ID, "serverId": r.ID / 1000000}, true)
	if d["people"] != int64(123) || d["land"] != int64(456) || d["mission"] != int64(202) || d["techCount"] != int64(1) || d["petTid"] != int64(115001) || d["wonderUnlock"] != true || d["wonderClose"] != true {
		t.Fatalf("profile %v", d)
	}
	if d["giant"] != int64(102001) || d["giantSkinIndex"] != int64(0) || d["giantEffectTid"].(int64) <= 0 {
		t.Fatalf("giant presentation %v", d)
	}
	for _, key := range []string{"account", "attributes", "state", "data", "inventory", "mail"} {
		if _, ok := d[key]; ok {
			t.Fatalf("private field %s", key)
		}
	}
	query(map[string]any{"roleId": r.ID, "serverId": 999}, false)
	query(map[string]any{"roleId": r.ID, "serverId": 1, "extParam": "5066"}, false)
	query(map[string]any{"roleId": int64(999), "serverId": 1}, false)
	after, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(after)
	if string(before) != string(encoded) {
		t.Fatal("public query changed persisted profile")
	}
}
