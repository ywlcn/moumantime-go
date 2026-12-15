package progression

import (
	"encoding/json"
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

func TestLocalFourSeaProductionExploreAndPersistence(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792980300, 0)
	started := now
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	ctx := &message.Context{Store: st, Engine: engine, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	account := "four-sea-local-production"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.ID = 92001
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 2066), 1)
		r.Set(gameplay.Key(13005, 125011), 999)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, args map[string]any, success bool) map[string]any {
		t.Helper()
		if args == nil {
			args = map[string]any{}
		}
		args["activityId"] = 866
		seq++
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fourSea", Operation: op, Data: args})
		if err != nil {
			t.Fatal(err)
		}
		if (out.Response.Code == nil) != success {
			t.Fatalf("%s success=%v: %#v", op, success, out.Response)
		}
		if !success {
			return nil
		}
		return out.Response.Data.(map[string]any)
	}
	count := func(id int64) int64 {
		r, _ := st.LoadOrCreate(account, func() *storage.Role { return nil })
		return gameplay.Get(r, gameplay.Key(13005, id))
	}
	call("enterAct", nil, true)
	if count(125010) != 30 {
		t.Fatal("initial energy")
	}
	call("enterAct", nil, true)
	call("executeExplore", nil, false)
	call("explore", map[string]any{"useCnt": 2}, false)
	initialCoin := count(100000)
	opened := false
	for i := 0; i < 15; i++ {
		out := call("explore", map[string]any{"useCnt": 0}, true)
		raw, _ := json.Marshal(out["eventDoingInfo"])
		var ev map[string]any
		_ = json.Unmarshal(raw, &ev)
		point := gameconfig.Number(ev["pointId"])
		if cfg.Get("FourSeaPoint", point) == nil {
			t.Fatal("unknown generated point")
		}
		event := gameconfig.Number(ev["eventId"])
		if i == 0 {
			st.Close()
			st, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			ctx.Store = st
			s = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
			restored := call("enterAct", nil, true)["userData"].(map[string]any)
			again, _ := json.Marshal(restored["eventDoingInfo"])
			if string(raw) != string(again) {
				t.Fatal("restart changed seeded event", string(raw), string(again))
			}
			call("explore", map[string]any{"useCnt": 0}, false)
		}
		if event == 2001 && count(125012) == 0 || event == 2002 && count(125013) == 0 {
			call("executeExplore", nil, false)
			call("playerActionExplore", map[string]any{"action": 2}, true)
			continue
		}
		remainingHP := int64(0)
		if npc, ok := ev["targetNpc"].(map[string]any); ok {
			remainingHP = gameconfig.Number(npc["blood"])
		}
		for attack := 0; attack < 100; attack++ {
			result := call("executeExplore", nil, true)
			damage, present := result["damage"]
			if !present || gameconfig.Number(damage) != remainingHP-gameconfig.Number(result["blood"]) {
				t.Fatal("native damage must equal actual target HP reduction", remainingHP, result)
			}
			remainingHP = gameconfig.Number(result["blood"])
			if gameconfig.Number(result["blood"]) == 0 {
				break
			}
			call("executeExplore", nil, false)
			now = now.Add(time.Minute)
			if attack == 99 {
				t.Fatal("monster never depleted")
			}
		}
		call("executeExplore", nil, false)
		if count(125018) > 0 {
			before := count(100000)
			call("playerOpenBox", map[string]any{"boxId": 125018, "count": 1}, true)
			if count(100000) != before+100 {
				t.Fatal("box did not credit inventory")
			}
			opened = true
		}
	}
	expectedEnergy := int64(15) + int64(now.Sub(started)/time.Second)/900
	if !opened || count(100000) <= initialCoin || count(125007) <= 0 || count(125010) != expectedEnergy {
		t.Fatal("production reward/energy chain", opened, count(125010))
	}
	before := count(125007)
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	s = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call("enterAct", nil, true)
	if count(125007) != before || count(125010) != expectedEnergy {
		t.Fatal("restart reset exploration inventory")
	}
	call("unlockBoat", map[string]any{"boatId": 2}, true)
	call("selectBoat", map[string]any{"boatId": 2}, true)
	call("leaveAct", nil, true)
	call("explore", map[string]any{"useCnt": 0}, false)
	call("enterAct", nil, true)
	created := call("teamCreate", map[string]any{"teamName": "四海验证", "firstCreateFlg": true}, true)["teamInfo"].(map[string]any)
	teamID := gameconfig.Number(created["teamId"])
	owner := s
	helperAccount := "four-sea-local-helper"
	hr, er := st.Transaction(helperAccount, func() *storage.Role { return user.Initial(helperAccount) }, func(r *storage.Role) error {
		r.ID = 92002
		r.Set(7001, "Fixture helper")
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 2066), 1)
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	helper := &message.Session{Account: helperAccount, RoleID: hr.ID, Authenticated: true}
	s = helper
	call("enterAct", nil, true)
	call("joinTeam", map[string]any{"teamId": teamID}, true)
	s = owner
	call("teamApplyAgree", map[string]any{"playerId": helper.RoleID}, true)
	var eventID int64
	for i := 0; i < 10; i++ {
		result := call("explore", map[string]any{"useCnt": 0}, true)
		raw, _ := json.Marshal(result["eventDoingInfo"])
		var ev map[string]any
		_ = json.Unmarshal(raw, &ev)
		if ev["targetNpc"] != nil {
			eventID = gameconfig.Number(ev["id"])
			break
		}
		call("playerActionExplore", map[string]any{"action": 2}, true)
	}
	if eventID == 0 {
		t.Fatal("seeded exploration produced no help target")
	}
	call("playerActionExplore", map[string]any{"action": 1}, true)
	assertNotice := func(session *message.Session, opcode int, kind int64) {
		t.Helper()
		for _, push := range ctx.Drain(session) {
			n, ok := push.Data.(map[string]any)
			if !ok || push.OpCode != opcode || gameconfig.Number(n["type"]) != kind {
				continue
			}
			return
		}
		t.Fatalf("missing push %d type %d", opcode, kind)
	}
	assertNotice(helper, 1350036, 4)
	call("executeExplore", nil, true) // The discovery owner contributes before asking a teammate.
	s = helper
	helpReply := call("logMemberHelp", nil, true)
	if gameconfig.Number(helpReply["helpCount"]) != 3 {
		t.Fatal("native help list missing fresh daily allowance", helpReply["helpCount"])
	}
	helpLog := helpReply["helpItem"].([]any)
	if len(helpLog) == 0 {
		t.Fatal("real marked event missing from team help")
	}
	for i := 0; i < 3; i++ {
		result := call("logHelpAttack", map[string]any{"id": eventID, "playerId": owner.RoleID}, true)
		if remaining := gameconfig.Number(call("logMemberHelp", nil, true)["helpCount"]); remaining != int64(2-i) {
			t.Fatalf("native help count after attack = %d, want %d", remaining, 2-i)
		}
		if gameconfig.Number(result["blood"]) == 0 {
			break
		}
		call("logHelpAttack", map[string]any{"id": eventID, "playerId": owner.RoleID}, false)
		now = now.Add(time.Minute)
	}
	if completedForHelper := call("logMemberHelp", nil, true)["helpItem"].([]any); len(completedForHelper) != 0 {
		t.Fatal("helper received owner's claim button", completedForHelper)
	}
	s = owner
	completed := call("logMemberHelp", nil, true)["helpItem"].([]any)
	if len(completed) != 1 {
		t.Fatal("completed help record missing", completed)
	}
	names := completed[0].(map[string]any)["helpUsers"].([]string)
	if len(names) != 1 || names[0] != "Fixture helper" {
		t.Fatal("native helper name missing or duplicated", names)
	}
	delayed := *owner
	assertNotice(owner, 1350036, 5)
	beforeReward := count(125007)
	call("helpActionReward", map[string]any{"id": eventID}, true)
	for _, push := range ctx.Drain(&delayed) {
		if push.OpCode == 1350036 {
			if n, ok := push.Data.(map[string]any); ok && gameconfig.Number(n["type"]) == 5 {
				t.Fatal("claimed help red replayed")
			}
		}
	}
	call("helpActionReward", map[string]any{"id": eventID}, false)
	if count(125007) != beforeReward+10 {
		t.Fatal("help reward not credited exactly once")
	}
	if len(call("logPerson", nil, true)["item"].([]map[string]any)) == 0 || len(call("logBattleGround", nil, true)["item"].([]map[string]any)) == 0 {
		t.Fatal("actual settlements produced no reports")
	}
	call("getEnemyId", nil, true)
	energyBefore := count(125010)
	now = now.Add(900 * time.Second)
	for i := 0; i < 2; i++ {
		seq++
		result, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "item", Operation: "recoverItem", Data: map[string]any{"tid": 125010}})
		if err != nil || result.Response.Code != nil {
			t.Fatal("native recovery", result, err)
		}
	}
	call("enterAct", nil, true)
	if count(125010) != energyBefore+1 {
		t.Fatal("item/exploration recovery double credited", count(125010), energyBefore)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	s = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call("enterAct", nil, true)
	call("helpActionReward", map[string]any{"id": eventID}, false)
	if count(125010) != energyBefore+1 || count(125011) <= 999 {
		t.Fatal("reopen reset recovery/score inventory")
	}
	activityReg := message.NewRegistry()
	(&Module{Context: ctx}).registerActivities(activityReg)
	seq++
	detailResult, err := activityReg.Dispatch(s, proto.Request{Sequence: seq, Module: "activity", Operation: "detail", Data: map[string]any{"activityId": 866}})
	if err != nil || detailResult.Response.Code != nil {
		t.Fatal("native activity.detail", detailResult, err)
	}
	detail := detailResult.Response.Data.(map[string]any)["activity"].(map[string]any)
	dc := detail["detailConfig"].(map[string]any)
	var native map[string]any
	if err = json.Unmarshal([]byte(dc["uniqueConfig"].(string)), &native); err != nil {
		t.Fatal(err)
	}
	if len(native["region"].([]any)) != len(cfg.Tables["FourSeaMap"]) {
		t.Fatal("missing native map configuration")
	}
	if path := os.Getenv("FOUR_SEA_DETAIL_CHECK_OUTPUT"); path != "" {
		raw, _ := json.MarshalIndent(detail, "", "  ")
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("PASS: 2 accounts; native team create/join/approve, generated exploration/trade/box, helper attack and owner reward, duplicate refusal, Store reopen with fresh Session and preserved inventory")
}
