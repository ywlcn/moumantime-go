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

func TestTransportPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r, err := store.Transaction("transport-preference", func() *storage.Role { return user.Initial("transport-preference") }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8012), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	for i, data := range [][]any{{int64(4317), int64(847)}, {int64(4317), int64(0)}, {gameplay.Key(4317, 847), int64(847)}, {int64(4317), "847"}} {
		out, err := reg.Dispatch(s, proto.Request{Sequence: int64(i + 1), Module: "role", Operation: "updateDt", Data: data})
		if err != nil || (out.Response.Code == nil) != (i == 0) {
			t.Fatal(i, out, err)
		}
	}
	saved, err := store.LoadOrCreate(r.Account, nil)
	if err != nil || gameplay.Get(saved, 4317) != 847 {
		t.Fatal("setting lost", err)
	}
}
