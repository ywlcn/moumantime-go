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

func TestTeamWestLandTaskRegisteredClaims(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 6, 0, 0, 0, time.UTC) }}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := user.Initial("west-land-task-route")
	a.Set(5001, 29)
	a.Set(gameplay.Key(13005, 101000), 10000)
	if err = e.Sync(a); err != nil {
		t.Fatal(err)
	}
	world := fmt.Sprintf("\x00system/team-west-land/867/%d", gameplay.Get(a, 1061))
	w := &storage.Role{ID: 9000000000867, Account: world, Attributes: map[string]any{}}
	if err = e.EnsureTeamWestLandLocalRules(w); err != nil {
		t.Fatal(err)
	}
	rules, err := gameplay.TeamWestLandBoundTeamRules(w)
	if err != nil {
		t.Fatal(err)
	}
	state := gameplay.TeamWestLandExploreState{Begin: rules.Begin, Users: map[int64]*gameplay.TeamWestLandUser{a.ID: {Account: a.Account, Team: 1, Score: 10}}, Teams: map[int64]*gameplay.TeamWestLandExploreTeam{1: {Number: 1, Members: map[int64]string{a.ID: a.Account}, TotalScore: 20}}}
	raw, _ := json.Marshal(state)
	w.Data[gameplay.TeamWestLandWorldKey] = raw
	s.LoadOrCreate(a.Account, func() *storage.Role { return a })
	s.LoadOrCreate(world, func() *storage.Role { return w })
	m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerActivities(reg)
	sess := &message.Session{Account: a.Account, RoleID: a.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, args map[string]any, good bool) message.Result {
		t.Helper()
		seq++
		res, err := reg.Dispatch(sess, proto.Request{Sequence: seq, Module: "activity", Operation: op, Data: args})
		if err != nil || (res.Response.Code == nil) != good {
			t.Fatalf("%s %+v %v", op, res.Response, err)
		}
		return res
	}
	args := map[string]any{"activityId": 867, "idList": []any{int64(3200)}}
	out := call("getConditionRewards", args, true)
	if len(out.Pushes) != 1 || out.Pushes[0].OpCode != 1002 {
		t.Fatal("missing task detail push")
	}
	replay, err := reg.Dispatch(sess, proto.Request{Sequence: seq, Module: "activity", Operation: "getConditionRewards", Data: args})
	if err != nil || replay.Response.Code != nil {
		t.Fatal("same request replay", err)
	}
	call("getConditionRewards", args, false)
	call("buyMall", map[string]any{"activityId": 867, "mallId": 1, "count": 1}, true)
	call("getBattlePassRewards", args, true)
	call("getBattlePassRewards", args, false)
	call("getFundsAward", map[string]any{"activityId": 867}, true)
	call("getFundsAward", map[string]any{"activityId": 867}, false)
	call("buyMall", map[string]any{"activityId": 867, "mallId": 2, "count": 1}, true)
	call("getBattlePassRewards", map[string]any{"activityId": 867, "idList": []any{int64(3212)}}, true)
	call("getConditionRewards", map[string]any{"activityId": 867, "idList": []any{int64(3201)}}, false)
}
