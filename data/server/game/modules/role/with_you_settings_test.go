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

func TestWithYouDirtyPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := storage.New(t.TempDir())
	defer store.Close()
	r, err := store.Transaction("withyou-dirty", func() *storage.Role { return user.Initial("withyou-dirty") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5026), 1)
		r.Set(gameplay.Key(7144, 838), 10)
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
	if out := call([]any{gameplay.Key(5144, 838), true, gameplay.Key(6144, 838), true, gameplay.Key(8144, 838), int64(2), int64(9144), int64(838)}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call([]any{gameplay.Key(5144, 838), false, int64(11144), int64(999)}); out.Response.Code == nil {
		t.Fatal("forged score")
	}
	saved, _ := store.LoadOrCreate(r.Account, func() *storage.Role { return r })
	if gameplay.Get(saved, gameplay.Key(5144, 838)) != 1 || gameplay.Get(saved, 11144) != 0 {
		t.Fatal("batch rollback")
	}
}
