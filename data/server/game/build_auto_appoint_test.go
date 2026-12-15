package game_test

import (
	"fmt"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestAutoAppointActualRouteCapacityRollbackAndRemoval(t *testing.T) {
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
	g1, g2 := cfg.Tables["Giant"][0].N("tid"), cfg.Tables["Giant"][1].N("tid")
	initial := func() *storage.Role { return user.Initial("auto-appoint") }
	r, err := s.Transaction("auto-appoint", initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 401), 1)
		r.Set(gameplay.Key(2020, 401), 1)
		r.Set(gameplay.Key(1022, g1), 1)
		r.Set(gameplay.Key(1022, g2), 1)
		for _, row := range cfg.Tables["BuildSeat"] {
			if row.N("build") == 401 {
				r.Set(gameplay.Key(11020, row.N("tid")), 1)
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	call := func(data any, want bool) {
		t.Helper()
		res, err := reg.Dispatch(&message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "build", Operation: "autoAppoint", Data: data})
		if err != nil || (res.Response.Code == nil) != want {
			t.Fatal("appointment response", err, res.Response.Code)
		}
	}
	layout := func(gs, es, rs map[string]any) any {
		return map[string]any{"remove": false, "giants": gs, "embassies": es, "relatives": rs}
	}
	gs := map[string]any{fmt.Sprint(g1): int64(401)}
	empty := map[string]any{}
	call(layout(gs, empty, empty), true)
	call(layout(map[string]any{fmt.Sprint(g1): int64(401), fmt.Sprint(g2): int64(401)}, empty, empty), false)
	call(layout(empty, map[string]any{"1999999": int64(401)}, empty), false)
	loaded, err := s.LoadOrCreate(r.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(14022, g1)) != 401 || gameplay.Get(loaded, gameplay.Key(14022, g2)) != 0 {
		t.Fatal("refused layout changed assignments")
	}
	full, err := reg.Dispatch(&message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 2, Module: "build", Operation: "appoint", Data: map[string]any{"giantTid": g2, "buildTid": int64(401)}})
	if err != nil || full.Response.Code == nil {
		t.Fatal("direct appointment bypassed capacity", err)
	}
	call(map[string]any{"remove": true}, true)
	loaded, err = s.LoadOrCreate(r.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(14022, g1)) != 0 {
		t.Fatal("remove did not persist")
	}
}
