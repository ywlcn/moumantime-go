package progression

import (
	"fmt"
	"shiguang/game/message"
	rolemodule "shiguang/game/modules/role"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestLuckCardNativeRoutesProducerDirtyAndPush(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := storage.New(t.TempDir())
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	r, err := st.Transaction("luck-native", func() *storage.Role { return user.Initial("luck-native") }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5201), 1); r.Set(1061, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerLuckCardWorld(reg, "luck-native-world")
	(&rolemodule.Module{Context: ctx}).RegisterHandlers(reg)
	reg.Register("localtest", "buy", func(s *message.Session, q proto.Request) (message.Result, error) {
		return ctx.Mutate(s, q, func(r *storage.Role) (any, error) {
			return e.GenericActivityCommand(r, 857, "buyMall", map[string]any{"mallId": int64(3), "count": int64(1)})
		})
	})
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	dispatch := func(mod, op string, v any) message.Result {
		seq++
		out, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: v})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	base := func() map[string]any { return map[string]any{"activityId": 857} }
	for _, op := range []string{"enter", "openFire", "awardGroup", "awardCard", "release", "exChange", "useAbleCardList", "cancelExchange", "refuseExchange", "awardFire", "list", "searchPlayer"} {
		x := base()
		x["extra"] = 1
		if dispatch("luckCard", op, x).Response.Code == nil {
			t.Fatal("unknown field", op)
		}
	}
	if out := dispatch("role", "updateDt", []any{int64(1141), int64(0), int64(2141), false, int64(3141), int64(857)}); out.Response.Code != nil {
		t.Fatal("original setAct dirty acknowledgement", out)
	}
	npc := base()
	npc["id"] = 1
	if out := dispatch("luckCard", "awardFire", npc); out.Response.Code != nil {
		t.Fatal("NPC before opening card page", out)
	}
	out := dispatch("localtest", "buy", nil)
	if out.Response.Code != nil {
		t.Fatal(out)
	}
	found := false
	for _, p := range out.Pushes {
		if p.OpCode == 501601 {
			found = p.Data.(map[string]any)["baoZhuNum"] == int64(4)
		}
	}
	if !found {
		t.Fatal("mall inventory did not refresh MLuckCard cache")
	}
	out = dispatch("luckCard", "enter", base())
	found = false
	for _, p := range out.Pushes {
		found = found || p.OpCode == 501607
	}
	if out.Response.Code != nil || !found {
		t.Fatal("full card snapshot missing", out)
	}
	x := base()
	x["num"] = 1
	out = dispatch("luckCard", "openFire", x)
	if out.Response.Code != nil {
		t.Fatal(out)
	}
	for i := 0; i < len(out.Response.Changed); i += 2 {
		if fmt.Sprint(out.Response.Changed[i]) == "1141" {
			t.Fatal("draw count projected before original client ++")
		}
	}
	seq--
	if repeat := dispatch("luckCard", "openFire", x); repeat.Response.Code != nil {
		t.Fatal(repeat)
	}
	if out = dispatch("role", "updateDt", []any{int64(1141), int64(1)}); out.Response.Code != nil {
		t.Fatal("native draw ack", out)
	}
	if out = dispatch("role", "updateDt", []any{int64(1141), int64(999)}); out.Response.Code == nil {
		t.Fatal("forged draw count")
	}
	if out = dispatch("role", "updateDt", []any{int64(2141), true}); out.Response.Code == nil {
		t.Fatal("early skip animation")
	}
	saved, _ := st.LoadOrCreate(r.Account, func() *storage.Role { return r })
	if gameplay.Get(saved, gameplay.Key(13005, 128001)) != 3 || gameplay.Get(saved, 1141) != 1 {
		t.Fatal("replay debit/count")
	}
	guides := []int64{5151, 5152}
	for _, id := range guides {
		if er := e.Guide(saved, id); er != nil {
			t.Fatal("native guide eligibility", id, er)
		}
	}
}
