package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestTeamWestLandTeamRoutesBindingAndReceipt(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := int64(1792400000)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	ctx := &message.Context{Store: store, Engine: engine, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerTeamWestLandTeamWorld(reg, "west-world")
	sessions := map[string]*message.Session{}
	for id := int64(1); id <= 2; id++ {
		account := fmt.Sprintf("west-%d", id)
		r, er := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = id
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 8030), 1)
			r.Set(gameplay.Key(13005, 100001), 20)
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions[account] = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	}
	seq := int64(0)
	call := func(account, op string, args map[string]any) message.Result {
		t.Helper()
		seq++
		if args == nil {
			args = map[string]any{}
		}
		args["activityId"] = int64(867)
		out, er := reg.Dispatch(sessions[account], proto.Request{Sequence: seq, Module: "teamWestLand", Operation: op, Data: args})
		if er != nil {
			t.Fatal(op, er)
		}
		return out
	}
	if call("west-1", "enter", nil).Response.Code == nil {
		t.Fatal("unbound activity accepted")
	}
	for _, op := range []string{"enter", "teamList", "teamSearch", "teamDetail", "teamCreate", "teamApply", "teamCancelApply", "teamApplyList", "teamApplyVerify", "teamKickOut", "teamLeave", "teamDissolve"} {
		if call("west-1", op, map[string]any{"untrustedRules": true}).Response.Code == nil {
			t.Fatal("extra fields accepted", op)
		}
	}
	rules := gameplay.TeamWestLandTeamRules{TeamWestLandMarkRules: gameplay.TeamWestLandMarkRules{Begin: now - 10, End: now + 86400}, NameLimit: 8, CreateItem: 100001, CreateCost: 6, ApplyLimit: 10, UserApplyLimit: 2, JoinCD: 60, PageSize: 10}
	_, err = store.Transaction("west-world", func() *storage.Role {
		return &storage.Role{ID: 999, Account: "west-world", Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		r.Data = map[string]json.RawMessage{}
		b, er := json.Marshal(rules)
		r.Data[gameplay.TeamWestLandRulesKey] = b
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if call("west-1", "enter", nil).Response.Code != nil {
		t.Fatal("bound enter refused")
	}
	out := call("west-1", "teamCreate", map[string]any{"teamName": "使团"})
	if out.Response.Code != nil {
		t.Fatal(out.Response.Code)
	}
	team := out.Response.Data.(map[string]any)["teamData"].(map[string]any)["teamNo"]
	request := proto.Request{Sequence: seq, Module: "teamWestLand", Operation: "teamCreate", Data: map[string]any{"activityId": int64(867), "teamName": "使团"}}
	replay, err := reg.Dispatch(sessions["west-1"], request)
	if err != nil || replay.Response.Code != nil {
		t.Fatal("replay", err, replay.Response.Code)
	}
	request.Data = map[string]any{"activityId": int64(867), "teamName": "篡改"}
	changed, err := reg.Dispatch(sessions["west-1"], request)
	if err != nil || changed.Response.Code == nil {
		t.Fatal("changed same seq accepted", err)
	}
	for _, op := range []string{"teamSearch", "teamDetail"} {
		if call("west-2", op, map[string]any{"teamNo": team}).Response.Code != nil {
			t.Fatal(op)
		}
	}
	if call("west-2", "teamList", map[string]any{"filterSameServer": true, "filterSameUnion": false, "page": 0}).Response.Code != nil {
		t.Fatal("teamList")
	}
	if call("west-2", "teamApply", map[string]any{"teamNo": team}).Response.Code != nil {
		t.Fatal("apply")
	}
	if call("west-2", "teamCancelApply", map[string]any{"teamNo": team}).Response.Code != nil {
		t.Fatal("cancel")
	}
	if call("west-2", "teamApply", map[string]any{"teamNo": team}).Response.Code != nil {
		t.Fatal("reapply")
	}
	if call("west-1", "teamApplyList", nil).Response.Code != nil {
		t.Fatal("applyList")
	}
	if call("west-1", "teamApplyVerify", map[string]any{"teamNo": team, "userIds": []any{int64(2)}, "approved": true}).Response.Code != nil {
		t.Fatal("verify")
	}
	if call("west-1", "teamKickOut", map[string]any{"userId": int64(2)}).Response.Code != nil {
		t.Fatal("kick")
	}
	now += 61
	if call("west-2", "teamApply", map[string]any{"teamNo": team}).Response.Code != nil {
		t.Fatal("after cooldown")
	}
	if call("west-1", "teamApplyVerify", map[string]any{"teamNo": team, "userIds": []any{int64(2)}, "approved": true}).Response.Code != nil {
		t.Fatal("verify again")
	}
	if call("west-2", "teamLeave", nil).Response.Code != nil {
		t.Fatal("leave")
	}
	if call("west-1", "teamDissolve", nil).Response.Code != nil {
		t.Fatal("dissolve")
	}
	now += 61
	if call("west-1", "teamCreate", map[string]any{"teamName": "再建"}).Response.Code != nil {
		t.Fatal("create with cost")
	}
	r, err := store.LoadOrCreate("west-1", func() *storage.Role { return user.Initial("west-1") })
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 100001)) != 14 {
		t.Fatal("debit", err)
	}
	// Expected refusals do not poison the same authenticated session.
	sessions["west-2"].RoleID = 1
	if call("west-2", "enter", nil).Response.Code == nil {
		t.Fatal("identity substitution accepted")
	}
	sessions["west-2"].RoleID = 2
	if call("west-2", "enter", nil).Response.Code != nil {
		t.Fatal("session unusable after refusal")
	}
}
