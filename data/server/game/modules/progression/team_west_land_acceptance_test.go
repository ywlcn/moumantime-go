package progression

import (
	"bytes"
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

// Two isolated test accounts use only registered production operations to
// generate teams, chapters, monsters, receipts and rewards. Setup supplies
// identity/unlock and purchase currency, never progression or event fixtures.
func TestTeamWestLandAcceptanceTwoPlayersReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	now := int64(1792198800)
	day := (now + 28800) / 86400
	now = (day-(day+3)%7)*86400 - 28800 + 3600
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	ctx := &message.Context{Engine: e, Store: s, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sessions := map[string]*message.Session{}
	for _, account := range []string{"accept-west-a", "accept-west-b"} {
		role, er := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 8030), 1)
			r.Set(gameplay.Key(13005, 101000), 100)
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions[account] = &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	}
	seq := int64(100)
	dispatch := func(account, module, op string, args map[string]any, refused bool) map[string]any {
		t.Helper()
		seq++
		if args == nil {
			args = map[string]any{}
		}
		args["activityId"] = int64(867)
		var buffer bytes.Buffer
		encoder := msgpack.NewEncoder(&buffer)
		encoder.UseCompactInts(true)
		if er := encoder.Encode(map[string]any{"": seq, "mod": module, "op": op, "data": args}); er != nil {
			t.Fatal(er)
		}
		var request proto.Request
		if er := msgpack.Unmarshal(buffer.Bytes(), &request); er != nil {
			t.Fatal(er)
		}
		decoded, er := message.Object(request.Data)
		if er != nil {
			t.Fatal(er)
		}
		if _, ok := decoded["activityId"].(uint16); !ok {
			t.Fatalf("compact wire did not produce uint16 activityId: %T", decoded["activityId"])
		}
		result, er := reg.Dispatch(sessions[account], request)
		if er != nil || (result.Response.Code != nil) != refused {
			t.Fatalf("%s %s.%s error=%v refusal=%v expected=%v", account, module, op, er, result.Response.Code, refused)
		}
		if refused {
			return nil
		}
		raw, er := json.Marshal(result.Response.Data)
		if er != nil {
			t.Fatal(er)
		}
		var out map[string]any
		if er = json.Unmarshal(raw, &out); er != nil {
			t.Fatal(er)
		}
		return out
	}
	a, b := "accept-west-a", "accept-west-b"
	dispatch(a, "teamWestLand", "enter", nil, false)
	dispatch(b, "teamWestLand", "enter", nil, false)
	created := dispatch(a, "teamWestLand", "teamCreate", map[string]any{"teamName": "验收使团"}, false)
	teamID := gameconfig.Number(created["teamData"].(map[string]any)["teamNo"])
	dispatch(b, "teamWestLand", "teamApply", map[string]any{"teamNo": teamID}, false)
	dispatch(a, "teamWestLand", "teamApplyVerify", map[string]any{"teamNo": teamID, "userIds": []any{sessions[b].RoleID}, "approved": true}, false)
	dispatch(a, "teamWestLand", "exploreEnter", nil, false)
	dispatch(b, "teamWestLand", "exploreEnter", nil, false)
	world, er := s.LoadOrCreate("\x00system/team-west-land/867/1", nil)
	if er != nil {
		t.Fatal(er)
	}
	rules, er := gameplay.TeamWestLandBoundTeamRules(world)
	if er != nil {
		t.Fatal(er)
	}
	if now != rules.Begin+3600 {
		t.Fatal("acceptance clock not at activity start")
	}
	t.Log("PASS two independent accounts: enter/create/apply/approve/exploreEnter via full Registry")
	elites, normals, opened := 0, 0, 0
	for step := 0; step < 100; step++ {
		now += 1440 * 6
		view := dispatch(a, "teamWestLand", "exploreEnter", nil, false)["view"].(map[string]any)
		chapter := view["currentChapter"].(map[string]any)
		if chapter["advanceReady"] == true {
			break
		}
		front := chapter["frontierPointIds"].([]any)
		if len(front) == 0 {
			t.Fatal("missing production frontier")
		}
		args := map[string]any{"chapterId": int64(1), "pointId": gameconfig.Number(front[0])}
		result := dispatch(a, "teamWestLand", "explorePoint", args, false)
		point := result["view"].(map[string]any)["exploreResult"].(map[string]any)
		opened++
		event := gameconfig.Number(point["eventId"])
		if event == 1111 {
			dispatch(a, "teamWestLand", "attackMonster", args, false)
			normals++
		}
		if event == 1211 {
			dispatch(a, "teamWestLand", "markMonster", args, false)
			dispatch(a, "teamWestLand", "attackMonster", args, false)
			dispatch(b, "teamWestLand", "assistList", nil, false)
			dispatch(b, "teamWestLand", "assistAttack", args, false)
			dispatch(a, "teamWestLand", "assistReward", args, false)
			dispatch(b, "teamWestLand", "assistReward", args, false)
			dispatch(b, "teamWestLand", "assistReward", args, true)
			elites++
		}
	}
	if elites == 0 || normals == 0 || opened == 0 {
		t.Fatal("missing generated battle coverage", opened, normals, elites)
	}
	dispatch(a, "teamWestLand", "teamFundActivateRewardClaim", nil, true)
	for _, account := range []string{a, b} {
		dispatch(account, "activity", "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)}, false)
	}
	for _, account := range []string{a, b} {
		dispatch(account, "teamWestLand", "teamFundActivateRewardClaim", nil, false)
		dispatch(account, "teamWestLand", "teamFundActivateRewardClaim", nil, true)
	}
	dispatch(a, "teamWestLand", "goNextChapter", map[string]any{"chapterId": int64(1)}, false)
	dispatch(b, "teamWestLand", "catchUpChapter", nil, false)
	balances := map[string]int64{}
	for _, account := range []string{a, b} {
		role, er := s.LoadOrCreate(account, nil)
		if er != nil {
			t.Fatal(er)
		}
		if gameplay.Get(role, gameplay.Key(13005, 101000)) != 80 {
			t.Fatal("purchase not consumed")
		}
		balances[account] = gameplay.Get(role, gameplay.Key(13005, 100001))
		if balances[account] <= 20 {
			t.Fatal("reward not persisted")
		}
	}
	t.Logf("PASS generated %d points, %d ordinary monsters, %d elite cooperative kills; both paid/claimed; duplicate claims refused; chapter 2/catch-up", opened, normals, elites)
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Fresh Context/Registry and fresh authenticated sessions, without retained
	// in-memory queues or session receipts. This is not a network login test.
	ctx = &message.Context{Engine: e, Store: s, Initialize: user.Initial}
	reg = message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	for _, account := range []string{a, b} {
		role, er := s.LoadOrCreate(account, nil)
		if er != nil {
			t.Fatal(er)
		}
		sessions[account] = &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
		entry := dispatch(account, "teamWestLand", "enter", nil, false)
		if gameconfig.Number(entry["teamData"].(map[string]any)["teamNo"]) != teamID {
			t.Fatal("lost team on new session")
		}
		view := dispatch(account, "teamWestLand", "exploreEnter", nil, false)["view"].(map[string]any)
		if gameconfig.Number(view["self"].(map[string]any)["chapterId"]) != 2 {
			t.Fatal("lost chapter")
		}
		dispatch(account, "teamWestLand", "teamFundActivateRewardClaim", nil, true)
		role, _ = s.LoadOrCreate(account, nil)
		if gameplay.Get(role, gameplay.Key(13005, 100001)) != balances[account] {
			t.Fatal("reopen changed reward")
		}
		logs := dispatch(account, "teamWestLand", "logList", map[string]any{"limit": int64(100)}, false)
		if len(logs["logs"].([]any)) == 0 {
			t.Fatal("lost event logs")
		}
	}
	t.Log("PASS Store reopened, fresh Context/Registry and two new authenticated Sessions preserve team/chapter/rewards/logs; claimed fund remains refused")
}
