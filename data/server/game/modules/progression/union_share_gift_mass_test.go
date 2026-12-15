package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestUnionShareGiftMassRegisteredProducer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	stamp := time.Now().UnixNano()
	base := stamp%1000000000000 + 1000000
	leader := fmt.Sprintf("mass-adapter-%d-leader", stamp)
	member := fmt.Sprintf("mass-adapter-%d-member", stamp)
	world := fmt.Sprintf("mass-adapter-%d-world", stamp)
	unionID := base + 3
	inits := map[string]func() *storage.Role{}
	for i, acc := range []string{leader, member, leader + "-3", leader + "-4", leader + "-5"} {
		i, acc := i, acc
		inits[acc] = func() *storage.Role { r := user.Initial(acc); r.ID = base + int64(i) + 1; return r }
	}
	inits[world] = func() *storage.Role { return &storage.Role{Account: world, ID: base, Attributes: map[string]any{}} }
	_, err = store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{unionID: {ID: unionID, Level: 3, Leader: base + 1, Members: map[int64]gameplay.UnionMember{base + 1: {ID: base + 1, Account: leader}, base + 2: {ID: base + 2, Account: member}}}}}
		for _, acc := range []string{leader + "-3", leader + "-4", leader + "-5"} {
			p := rs[acc]
			u.Guilds[unionID].Members[p.ID] = gameplay.UnionMember{ID: p.ID, Account: acc}
		}
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		for _, acc := range []string{leader, member} {
			r := rs[acc]
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			r.Set(gameplay.Key(2004, 5077), true)
			r.Set(3061, now.Add(-8*24*time.Hour).Unix())
			r.Set(gameplay.Key(2021, 1), 101)
			r.Set(gameplay.Key(59041, 1), 7)
			r.Set(gameplay.Key(90041, 1), 6)
			r.Set(gameplay.Key(13005, cfg.Constants.N("WAR_GRAB_ITEM")), cfg.Constants.N("MASS_COST"))
			if er = e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarMass(reg, world)
	m.registerUnionShareGift(reg, world)
	sessions := map[string]*message.Session{leader: {Account: leader, RoleID: base + 1, Authenticated: true}, member: {Account: member, RoleID: base + 2, Authenticated: true}}
	frames := map[string]any{}
	call := func(acc, module, op string, data any) message.Result {
		t.Helper()
		v, er := reg.Dispatch(sessions[acc], proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		if er != nil || v.Response.Code != nil {
			t.Fatalf("%s.%s refused: %+v %v", module, op, v.Response, er)
		}
		frames[module+"."+op] = v.Response
		return v
	}
	events := call(leader, "warGrab", "getEventList", map[string]any{}).Response.Data.(map[string]any)["massInfoList"].([]any)
	if len(events) != 1 {
		t.Fatal("discovery missing", events)
	}
	room := events[0].(map[string]any)
	massID := room["massId"].(int64)
	city := room["eventCityTid"].(int64)
	call(leader, "warGrab", "begin", map[string]any{"massId": massID, "timeIdx": int64(0), "soldier": int64(1), "count": int64(6), "pathList": []any{city}})
	call(member, "warGrab", "join", map[string]any{"massId": massID, "soldier": int64(1), "count": int64(6), "pathList": []any{city}})
	now = now.Add(time.Hour)
	call(leader, "warGrab", "getMassInfoList", map[string]any{})
	pushes := ctx.Drain(sessions[member])
	frames["memberProductionPushes"] = pushes
	giftID := int64(0)
	seenView := false
	for _, push := range pushes {
		if push.OpCode == 20130104 {
			giftID = push.Data.(map[string]any)["record"].(map[string]any)["shareGiftId"].(int64)
		}
		if push.OpCode == 611951 {
			seenView = true
		}
	}
	if giftID <= 0 || !seenView {
		t.Fatal("missing source-bound production pushes", pushes)
	}
	call(member, "unionShareGift", "login", map[string]any{"unionId": unionID})
	claim := call(member, "unionShareGift", "receive", map[string]any{"unionId": unionID, "giftId": giftID})
	if len(claim.Response.Changed) == 0 {
		t.Fatal("claim attribute change missing")
	}
	frames["memberClaimPushes"] = ctx.Drain(sessions[member])
	if p := os.Getenv("SHIGUANG_UNION_SHARE_MASS_ADAPTER_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(frames, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
