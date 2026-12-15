package progression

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

func TestFiveHillLocalRealUnionHelpAndGift(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 1000)
		r.Set(gameplay.Key(2004, 5037), 1)
		r.Set(gameplay.Key(13005, 137014), 10)
		r.Set(gameplay.Key(13005, 101000), 10000)
		if err := e.Sync(r); err != nil {
			t.Fatal(err)
		}
		r.Set(5015, 1)
		return r
	}
	ctx := &message.Context{Store: st, Engine: e, Initialize: init}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	seq := int64(0)
	call := func(s *message.Session, module, op string, data map[string]any, accept bool) message.Result {
		t.Helper()
		seq++
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: module, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != accept {
			t.Fatalf("%s.%s %+v %v", module, op, out.Response, err)
		}
		return out
	}
	sessions := []*message.Session{}
	for _, account := range []string{"five-support-a", "five-support-b"} {
		r, err := st.LoadOrCreate(account, func() *storage.Role { return init(account) })
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	a, b := sessions[0], sessions[1]
	flag := int64(0)
	for _, row := range cfg.Tables["UnionFlag"] {
		if row.N("limit_lv") == 0 && row.N("item") == 0 {
			flag = row.N("tid")
			break
		}
	}
	call(a, "union", "create", map[string]any{"name": "五岳同盟", "declare": "真实操作验证", "flag": flag, "randAdd": true}, true)
	shared, _ := st.LoadOrCreate(unionAccount, unionInitial)
	u, err := gameplay.ReadUnions(shared)
	if err != nil {
		t.Fatal(err)
	}
	guild := u.ForRole(a.RoleID)
	if guild == nil {
		t.Fatal("union creation absent")
	}
	call(b, "union", "askJoin", map[string]any{"unionId": guild.ID}, true)
	args := map[string]any{"activityId": int64(863)}
	for _, s := range sessions {
		call(s, "fiveHill", "enterAct", args, true)
		call(s, "fiveHill", "enterMap", map[string]any{"activityId": int64(863), "mapId": int64(1)}, true)
	}
	call(a, "fiveHill", "getTeamMateIdList", args, true)
	call(a, "fiveHill", "roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": int64(6)}, true)
	call(a, "fiveHill", "executeEvent", args, true)
	call(a, "fiveHill", "getWorshipReward", args, true)
	call(a, "fiveHill", "getWorshipReward", args, false)
	call(a, "fiveHill", "roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": int64(1)}, true)
	call(a, "fiveHill", "doAction", map[string]any{"activityId": int64(863), "actionList": []any{int64(2)}}, true)
	help := map[string]any{"activityId": int64(863), "targetPlayerId": a.RoleID}
	call(b, "fiveHill", "helpFogAssist", help, true)
	call(b, "fiveHill", "helpFogAssist", help, false)
	call(a, "fiveHill", "executeEvent", args, true)
	load := func(s *message.Session) *storage.Role {
		r, err := st.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := load(a)
	currency := gameplay.Get(before, gameplay.Key(13005, 101000))
	energy := gameplay.Get(before, gameplay.Key(13005, 137015))
	call(a, "fiveHill", "buyPvpEnergy", args, true)
	after := load(a)
	if gameplay.Get(after, gameplay.Key(13005, 101000)) != currency-10 || gameplay.Get(after, gameplay.Key(13005, 137015)) != energy+1 {
		t.Fatal("PVP purchase mismatch")
	}
	giftBefore := gameplay.Get(after, gameplay.Key(13005, 137014))
	currency = gameplay.Get(after, gameplay.Key(13005, 101000))
	bought := call(a, "activity", "buyMall", map[string]any{"activityId": int64(863), "mallId": int64(863002), "count": int64(1)}, true)
	if len(bought.Pushes) == 0 {
		t.Fatal("purchase detail missing")
	}
	after = load(a)
	if gameplay.Get(after, gameplay.Key(13005, 101000)) != currency-10 || gameplay.Get(after, gameplay.Key(13005, 137014)) != giftBefore+1 {
		t.Fatal("actual gift purchase mismatch")
	}
	call(b, "fiveHill", "getMallBuyMemberInfo", args, true)
	call(a, "fiveHill", "roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": int64(2)}, true)
	if gameplay.Get(load(a), gameplay.Key(13005, 137014)) != giftBefore {
		t.Fatal("purchased dice not consumed")
	}
	for _, s := range sessions {
		before := gameplay.Get(load(s), gameplay.Key(13005, 137012))
		call(s, "fiveHill", "getUnionEnergy", args, true)
		if gameplay.Get(load(s), gameplay.Key(13005, 137012)) != before+1 {
			t.Fatal("union energy not granted")
		}
		call(s, "fiveHill", "getUnionEnergy", args, false)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	b = &message.Session{Account: b.Account, RoleID: b.RoleID, Authenticated: true}
	call(b, "fiveHill", "enterAct", args, true)
	call(b, "fiveHill", "getTeamMateIdList", args, true)
	call(b, "fiveHill", "getUnionEnergy", args, false)
	t.Log("real union create/join -> frozen fiveHill entry -> move/fog/help/reward -> mall purchase/dice consumption -> both members gift claims -> store reopen/new session -> duplicate refused")
}
