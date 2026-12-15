package role

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestKyotoDirtyPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	maker := func() *storage.Role { return user.Initial("kyoto-dirty") }
	r, err := store.Transaction("kyoto-dirty", maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5151), true)
		r.Set(gameplay.Key(13005, 101000), 100)
		for round := 0; round < 4; round++ {
			if round > 0 {
				if _, er := e.Kyoto(r, "reset", 1, 0, ""); er != nil {
					return er
				}
			}
			if _, er := e.Kyoto(r, "chooseReward", 1, 0, "101=1#102=1#103=1"); er != nil {
				return er
			}
			for i := 0; i < 9; i++ {
				if _, er := e.Kyoto(r, "shoot", 1, 1, ""); er != nil {
					return er
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Initialize: user.Initial, Engine: e}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(data []any) message.Result {
		out, er := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	if out := call([]any{gameplay.Key(2183, 845), true, gameplay.Key(3183, 845), true, gameplay.Key(4183, 845), true, gameplay.Key(5183, 845), e.Sec()}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call([]any{gameplay.Key(2183, 845), false, int64(6183), int64(999)}); out.Response.Code == nil {
		t.Fatal("forged kills")
	}
	saved, err := store.LoadOrCreate(r.Account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(2183, 845)) != 1 || gameplay.Get(saved, 6183) != 12 {
		t.Fatal("preference rollback")
	}
	if out := call([]any{gameplay.Key(2183, 846), true}); out.Response.Code == nil {
		t.Fatal("wrong scope")
	}
}
