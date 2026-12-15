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

func TestOtherAstrologyOnlyOwnedConfiguredSnapshot(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := "public-astrology-owner"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(1320, 174001), 1)
		p.Set(gameplay.Key(2320, 174001), 3)
		p.Set(gameplay.Key(2320, 174002), 9)
		p.Set(gameplay.Key(1320, 999999), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	query := func(server int64, want bool) any {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: "astrology-viewer", RoleID: 88, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: "getOtherAstrologyInfo", Data: map[string]any{"roleId": r.ID, "serverId": server}})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("query %v %v", out.Response.Code, err)
		}
		return out.Response.Data
	}
	b, _ := json.Marshal(query(r.ID/1000000, true))
	if string(b) != "{\"astrologyInfoList\":[{\"stepLv\":3,\"tid\":174001}]}" {
		t.Fatalf("snapshot %s", b)
	}
	query(999, false)
	_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(2320, 174001), -1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	query(1, false)
}
