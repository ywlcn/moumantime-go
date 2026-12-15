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

func TestFairyRabbitDirtyPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	maker := func() *storage.Role { return user.Initial("rabbit-dirty") }
	r, err := store.Transaction("rabbit-dirty", maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8035), true)
		r.Set(gameplay.Key(13005, 101000), 500)
		e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
		for f := int64(1); f <= 3; f++ {
			if _, er := e.FairyRabbit(r, "selectBigReward", map[string]int64{"floor": f, "index": 0, "id": 0}); er != nil {
				return er
			}
		}
		for i := 0; i < 10; i++ {
			if _, er := e.FairyRabbit(r, "draw", nil); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(data []any) message.Result {
		out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := call([]any{gameplay.Key(1337, 846), true, gameplay.Key(2337, 846), true}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call([]any{gameplay.Key(1337, 846), false, gameplay.Key(4337, 846), int64(100)}); out.Response.Code == nil {
		t.Fatal("forged draws")
	}
	saved, err := store.LoadOrCreate(r.Account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(1337, 846)) != 1 || gameplay.Get(saved, gameplay.Key(4337, 846)) != 10 {
		t.Fatal("preference rollback")
	}
	if out := call([]any{gameplay.Key(1337, 847), true}); out.Response.Code == nil {
		t.Fatal("invalid indexed preference")
	}
}
