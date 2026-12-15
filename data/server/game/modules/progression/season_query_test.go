package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestSeasonQueryRoute(t *testing.T) {
	cfg, er := gameconfig.Load("../../../pkg/gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	st, er := storage.New(t.TempDir())
	if er != nil {
		t.Fatal(er)
	}
	defer st.Close()
	r := user.Initial("season-route")
	r.Set(5001, 29)
	st.LoadOrCreate(r.Account, func() *storage.Role { return r })
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: st, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}}
	m.registerSeasonQuery(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	out, er := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "seasonActivity", Operation: "enter", Data: map[string]any{"activityId": 858}})
	if er != nil || out.Response.Code != nil {
		t.Fatalf("%v %v", out, er)
	}
	rr, _ := st.LoadOrCreate(r.Account, func() *storage.Role { return r })
	if gameplay.Get(rr, 1325) != 1 || gameplay.Get(rr, 9325) != 858 {
		t.Fatal("season DT missing")
	}
	out, er = reg.Dispatch(s, proto.Request{Sequence: 2, Module: "seasonActivity", Operation: "enter", Data: map[string]any{"activityId": 858, "score": 99}})
	if er != nil || out.Response.Code == nil {
		t.Fatal("unknown field accepted")
	}
}
