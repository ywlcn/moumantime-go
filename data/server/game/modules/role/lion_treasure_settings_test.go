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

func TestLionTreasureGuidePreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	maker := func() *storage.Role { return user.Initial("lion-dirty") }
	r, err := st.Transaction("lion-dirty", maker, func(r *storage.Role) error { r.Set(5001, 12); return e.Sync(r) })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Initialize: user.Initial, Engine: e}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(data []any) message.Result {
		out, er := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	if out := call([]any{int64(10106), true, int64(15106), true, gameplay.Key(18106, 844), false}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call([]any{int64(10106), false, gameplay.Key(1106, 844), int64(999)}); out.Response.Code == nil {
		t.Fatal("forged score accepted")
	}
	saved, er := st.LoadOrCreate(r.Account, maker)
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(saved, 10106) != 1 || gameplay.Get(saved, gameplay.Key(1106, 844)) != 0 {
		t.Fatal("guide rollback")
	}
	if out := call([]any{gameplay.Key(18106, 845), true}); out.Response.Code == nil {
		t.Fatal("scope accepted")
	}
}
