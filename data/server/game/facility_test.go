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

func TestFacilityRouteStateAndPower(t *testing.T) {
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
	initial := func() *storage.Role { return user.Initial("facility-route") }
	r, err := s.Transaction("facility-route", initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 403), 1)
		r.Set(gameplay.Key(2020, 403), 1)
		r.Set(gameplay.Key(4020, 403), 2300)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	before := gameplay.Get(r, 58099)
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: e}
	reg := game.New(ctx).Registry
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(tid any, ok bool) message.Result {
		t.Helper()
		res, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "build", Operation: "buildUnlockFacility", Data: map[string]any{"tid": tid}})
		if er != nil || (res.Response.Code == nil) != ok {
			t.Fatalf("facility response %v %v", res.Response.Code, er)
		}
		return res
	}
	call(int64(10302), false)
	call("10301", false)
	out := call(int64(10301), true)
	found := false
	for i := 0; i < len(out.Response.Changed); i += 2 {
		if out.Response.Changed[i] == gameplay.Key(29020, 10301) && gameconfig.Number(out.Response.Changed[i+1]) == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("facility delta missing")
	}
	call(int64(10301), false)
	r, err = s.LoadOrCreate(r.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 58099) != before+cfg.Get("Facility", 10301).N("power") {
		t.Fatal("facility power missing")
	}
	if err = e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 58099) != before+cfg.Get("Facility", 10301).N("power") {
		t.Fatal("facility power stacked on sync")
	}
}
