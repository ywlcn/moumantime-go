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

func TestTreasureHuntingDirtyPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	maker := func() *storage.Role { return user.Initial("hunting-dirty") }
	r, err := store.Transaction("hunting-dirty", maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5052), true)
		r.Set(gameplay.Key(13005, 142101), 10)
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
	if out := call([]any{int64(1155), true, int64(2155), true}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call([]any{int64(1155), false, int64(4155), int64(100)}); out.Response.Code == nil {
		t.Fatal("forged draws")
	}
	saved, err := store.LoadOrCreate(r.Account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 1155) != 1 || gameplay.Get(saved, 4155) != 1 {
		t.Fatal("preference rollback")
	}
	if out := call([]any{int64(101155), true}); out.Response.Code == nil {
		t.Fatal("invalid indexed preference")
	}
}
