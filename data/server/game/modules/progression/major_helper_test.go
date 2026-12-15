package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestMajorHelperRoutesBestAndBusinessRefusals(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	_, err := f.a.Transaction(f.actors[0].Account, func() *storage.Role { panic("missing") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(90041, 1), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: f.a, Engine: f.e, Initialize: func(account string) *storage.Role { panic("missing participant") }}}
	reg := message.NewRegistry()
	m.registerMajorHelperWorld(reg, "unused-helper-world", f.world)
	s := &message.Session{Account: f.actors[1].Account, RoleID: f.actors[1].ID, Authenticated: true}
	call := func(mod, op string, data any) message.Result {
		r, er := reg.Dispatch(s, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	if r := call("warGrab", "getMasterBestTeam", nil); r.Response.Code != nil || r.Response.Data.(map[string]any)["tid"] != int64(101) {
		t.Fatal(r)
	}
	for _, x := range []struct {
		mod, op string
		data    any
	}{{"majorPowers", "claimHelperReward", nil}, {"majorPowers", "claimHelperReward", map[string]any{"id": 1}}, {"warGrab", "beatCollect", map[string]any{"resId": 1}}, {"warGrab", "getMasterBestTeam", map[string]any{"masterId": f.actors[0].ID}}} {
		if call(x.mod, x.op, x.data).Response.Code == nil {
			t.Fatal("expected refusal", x.op)
		}
	}
	if call("warGrab", "getMasterBestTeam", nil).Response.Code != nil {
		t.Fatal("connection/session unusable after business refusals")
	}
}
