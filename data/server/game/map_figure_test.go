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
	"time"
)

func TestDecorationExpiryRouteChangedAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(2000000000, 0) }}
	r, err := s.Transaction("expiry-route", func() *storage.Role { return user.Initial("expiry-route") }, func(r *storage.Role) error {
		r.Set(10003, 1)
		r.Set(gameplay.Key(29003, 1), int64(1999999999))
		r.Set(6003, 1)
		r.Set(gameplay.Key(12003, 1), int64(2000000005))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	out, err := reg.Dispatch(&message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "decorate", Operation: "updateDecorateTime"})
	if err != nil || out.Response.Code != nil {
		t.Fatal(err, out.Response.Code)
	}
	found := false
	for i := 0; i < len(out.Response.Changed); i += 2 {
		if out.Response.Changed[i] == int64(10003) && out.Response.Changed[i+1] == int64(0) {
			found = true
		}
	}
	if !found {
		t.Fatal("expired badge delta missing")
	}
	s.Close()
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	x, err := reopened.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(x, 10003) != 0 || gameplay.Get(x, 6003) != 1 || gameplay.Get(x, gameplay.Key(29003, 1)) != 1999999999 {
		t.Fatal("expiry state/reload")
	}
}

func TestMapFigureRoutesDeltasRefusalAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	r, err := s.Transaction("map-figure-route", func() *storage.Role { return user.Initial("map-figure-route") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 2040), 1)
		r.Set(1007, 2)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: e}
	reg := game.New(ctx).Registry
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(module, op, field string, id any, want bool, key int64) {
		t.Helper()
		res, err := reg.Dispatch(session, proto.Request{Sequence: 1, Module: module, Operation: op, Data: map[string]any{field: id}})
		if err != nil || (res.Response.Code == nil) != want {
			t.Fatalf("%s.%s: %v %v", module, op, res.Response.Code, err)
		}
		if key != 0 {
			found := false
			for i := 0; i < len(res.Response.Changed); i += 2 {
				if res.Response.Changed[i] == key {
					found = true
				}
			}
			if !found {
				t.Fatal("missing state delta", key)
			}
		}
	}
	call("build", "mapTypeUnlock", "mapType", int64(4), true, gameplay.Key(14020, 4))
	call("build", "mapTypeUnlock", "mapType", int64(4), true, 0)
	call("build", "mapTypeUnlock", "mapType", int64(6), false, 0)
	call("build", "mapTypeUnlock", "tid", int64(1), false, 0)
	call("decorate", "useFigure", "tid", int64(2), true, 3003)
	call("decorate", "useFigure", "tid", int64(3), false, 0)
	call("decorate", "useFigure", "tid", "2", false, 0)
	call("decorate", "useHead", "tid", int64(1), true, 0)
	call("decorate", "useBorder", "tid", int64(1), true, 5003)
	call("decorate", "useBubble", "tid", int64(1), true, 8003)
	call("decorate", "useBadge", "tid", int64(1), false, 0)
	call("decorate", "useTitle", "tid", int64(1), false, 0)
	_, err = s.Transaction(r.Account, func() *storage.Role { return user.Initial(r.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(29003, 1), -1)
		r.Set(gameplay.Key(12003, 1), -1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call("decorate", "useBadge", "tid", int64(1), true, 10003)
	call("decorate", "useTitle", "tid", int64(1), true, 6003)
	call("build", "switchMap", "mapType", int64(4), false, 0)
	call("build", "switchMap", "mapType", int64(2), false, 0)
	call("build", "switchMap", "mapType", int64(1), true, 0)
	call("build", "quickUpgradeCheck", "check", true, false, 0)
	_, err = s.Transaction(r.Account, func() *storage.Role { return user.Initial(r.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 128), 1)
		r.Set(gameplay.Key(2004, 6300), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call("build", "quickUpgradeCheck", "check", true, true, 22020)
	call("build", "childAutoCheck", "check", true, true, 13020)
	call("build", "childAutoCheck", "check", int64(1), false, 0)
	call("build", "buildUnlockTool", "tid", int64(10101), false, 0)
	prepared, err := s.Transaction(r.Account, func() *storage.Role { return user.Initial(r.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 401), 1)
		r.Set(gameplay.Key(2020, 401), 20)
		r.Set(gameplay.Key(1012, 403), 1)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	toolPower := gameplay.Get(prepared, 58099)
	call("build", "buildUnlockTool", "tid", int64(10101), true, gameplay.Key(30020, 10101))
	call("build", "buildUnlockTool", "tid", int64(10101), true, 0)
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err = s.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 3003) != 2 || gameplay.Get(r, gameplay.Key(14020, 4)) != 1 {
		t.Fatal("state lost on reload")
	}
	if gameplay.Get(r, 22020) != 1 || gameplay.Get(r, 13020) != 1 || gameplay.Get(r, 25001) != 1 {
		t.Fatal("building settings lost")
	}
	if gameplay.Get(r, 58099) != toolPower+cfg.Get("Tool", 10101).N("power") {
		t.Fatal("tool power missing or duplicated")
	}
}
