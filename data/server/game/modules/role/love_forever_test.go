package role

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestLoveForeverDirtyPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := storage.New(t.TempDir())
	defer store.Close()
	r, err := store.Transaction("love-dirty", func() *storage.Role { return user.Initial("love-dirty") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8002), 1)
		if err := (&gameplay.Engine{Config: cfg}).LoveForeverProject(r); err != nil {
			return err
		}
		r.Set(3182, 3)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(data []any) message.Result {
		out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := call([]any{int64(5182), true}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call([]any{int64(5182), false, int64(10182), int64(999)}); out.Response.Code == nil {
		t.Fatal("forged score")
	}

	saved, _ := store.LoadOrCreate(r.Account, func() *storage.Role { return r })
	if gameplay.Get(saved, 5182) != 1 || gameplay.Get(saved, 10182) != 0 {
		t.Fatal("batch rollback")
	}
}
