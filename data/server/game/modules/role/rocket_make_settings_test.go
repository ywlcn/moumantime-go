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

func TestRocketMakeSettings(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r, err := st.Transaction("rocket-settings", func() *storage.Role { return user.Initial("rocket-settings") }, func(r *storage.Role) error { r.Set(5001, 29); return e.Sync(r) })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(v []any, want bool) {
		out, er := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: v})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatal(out, er)
		}
	}
	call([]any{gameplay.Key(4335, 841), true, int64(5335), false, gameplay.Key(6335, 841), true, int64(7335), e.Sec(), int64(8335), true, gameplay.Key(16335, 841), int64(181015), int64(11335), int64(841), int64(14335), int64(0), int64(15335), int64(0)}, true)
	call([]any{int64(14335), int64(841)}, false)
	call([]any{int64(15335), int64(841)}, false)
	call([]any{int64(11335), true}, false)
	call([]any{int64(2335), int64(999)}, false)
	call([]any{gameplay.Key(4335, 842), true}, false)
	call([]any{gameplay.Key(16335, 841), int64(182001)}, false)
}
