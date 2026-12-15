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

func TestOtherCarPersistedSnapshotAndUnsupportedStates(t *testing.T) {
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
	account := "public-car-owner"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(2004, 164), 1)
		p.Set(4098, 1)
		return e.Car(p, "unlockCar", 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	viewer := user.Initial("public-car-viewer")
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	query := func(server int64, extra bool, want bool) any {
		t.Helper()
		args := map[string]any{"roleId": r.ID, "serverId": server}
		if extra {
			args["extParam"] = "5066"
		}
		out, err := reg.Dispatch(&message.Session{Account: viewer.Account, RoleID: viewer.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: "getOtherCarInfo", Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("query: %v %v", out.Response.Code, err)
		}
		return out.Response.Data
	}
	b, _ := json.Marshal(query(r.ID/1000000, false, true))
	if string(b) != "{\"car\":1,\"carList\":[{\"car\":1,\"lv\":1}],\"lv\":1,\"star\":0}" {
		t.Fatalf("snapshot %s", b)
	}
	query(1, false, true)
	query(999, false, false)
	query(1, true, false)
	set := func(id, value int64) {
		t.Helper()
		_, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(id, value); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	set(gameplay.Key(2004, 2047), 1)
	query(1, false, false)
	set(gameplay.Key(2004, 2047), 0)
	set(5121, 1)
	query(1, false, false)
	set(5121, 0)
	set(2098, 999999)
	query(1, false, false)
	set(2098, 1)
	set(4098, 999999)
	query(1, false, false)
	set(4098, 1)
	set(gameplay.Key(5098, 1), 0)
	query(1, false, false)
	set(gameplay.Key(5098, 1), 1)
	query(1, false, true)
	set(gameplay.Key(2004, 164), 0)
	query(1, false, false)
}
