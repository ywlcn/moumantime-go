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
	"strings"
	"testing"
	"time"
)

func TestTeamWestLandLocalFullRegistryProduction(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := int64(1792400000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	ctx := &message.Context{Engine: e, Store: s, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	r, err := s.Transaction("west-local-production", func() *storage.Role { return user.Initial("west-local-production") }, func(r *storage.Role) error {
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 8030), 1)
		r.Set(gameplay.Key(13005, 178002), 7)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	recoverItem := func() {
		t.Helper()
		seq++
		out, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "item", Operation: "recoverItem", Data: map[string]any{"tid": int64(178002)}})
		if er != nil || out.Response.Code != nil {
			t.Fatal("actual recoverItem", er, out.Response.Code)
		}
	}
	recoverItem() // Published effect-11 items are polled even before joining.
	beforeTeam, _ := s.LoadOrCreate(session.Account, nil)
	if gameplay.Get(beforeTeam, gameplay.Key(13005, 178002)) != 7 {
		t.Fatal("pre-team polling reset existing inventory")
	}
	call := func(op string, args map[string]any) message.Result {
		t.Helper()
		seq++
		if args == nil {
			args = map[string]any{}
		}
		args["activityId"] = int64(867)
		out, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "teamWestLand", Operation: op, Data: args})
		if er != nil || out.Response.Code != nil {
			t.Fatal(op, er, out.Response.Code)
		}
		return out
	}
	call("enter", nil)
	created := call("teamCreate", map[string]any{"teamName": "自然使团"}).Response.Data.(map[string]any)
	teamID := created["teamData"].(map[string]any)["teamNo"].(int64)
	leader := session
	peer, err := s.Transaction("west-local-peer", func() *storage.Role { return user.Initial("west-local-peer") }, func(r *storage.Role) error { r.Set(1061, 1); r.Set(gameplay.Key(2004, 8030), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	session = &message.Session{Account: peer.Account, RoleID: peer.ID, Authenticated: true}
	call("enter", nil)
	call("teamApply", map[string]any{"teamNo": teamID})
	peerSession := session
	session = leader
	call("teamApplyVerify", map[string]any{"teamNo": teamID, "userIds": []any{peer.ID}, "approved": true})
	session = peerSession
	call("exploreEnter", nil)
	ctx.Drain(peerSession)
	session = leader
	entry := call("exploreEnter", nil).Response.Data
	recoverItem()
	wire, _ := json.Marshal(entry)
	var decoded struct {
		View struct {
			CurrentChapter struct {
				Frontier []int64 `json:"frontierPointIds"`
			} `json:"currentChapter"`
		} `json:"view"`
	}
	if err = json.Unmarshal(wire, &decoded); err != nil || len(decoded.View.CurrentChapter.Frontier) == 0 {
		t.Fatal("missing generated frontier", err)
	}
	args := map[string]any{"chapterId": int64(1), "pointId": decoded.View.CurrentChapter.Frontier[0]}
	opened := call("explorePoint", args).Response.Data
	pushes := ctx.Drain(peerSession)
	if len(pushes) != 1 || pushes[0].OpCode != 2770034 {
		t.Fatal("missing real exploration notification", pushes)
	}
	pushWire, _ := json.Marshal(pushes)
	for _, secret := range []string{"World", "Account", "system/", leader.Account, peer.Account} {
		if strings.Contains(string(pushWire), secret) {
			t.Fatal("private metadata leaked", secret)
		}
	}
	worldKey := "\x00system/team-west-land/867/1"
	w, _ := s.LoadOrCreate(worldKey, nil)
	var state gameplay.TeamWestLandExploreState
	if err = json.Unmarshal(w.Data[gameplay.TeamWestLandWorldKey], &state); err != nil {
		t.Fatal(err)
	}
	notice := &gameplay.TeamWestLandExplorePush{World: worldKey, Begin: state.Begin, Team: teamID, Sender: leader.RoleID, Chapter: 1, Point: decoded.View.CurrentChapter.Frontier[0]}
	old := *notice
	old.Begin--
	ctx.Enqueue(peer.Account, proto.Push{OpCode: 2770034, Data: &old})
	if got := ctx.Drain(peerSession); len(got) != 0 {
		t.Fatal("stale period push", got)
	}
	_, err = s.Transaction(worldKey, nil, func(r *storage.Role) error {
		delete(state.Teams[teamID].Members, peer.ID)
		state.Users[peer.ID].Team = 0
		raw, er := json.Marshal(state)
		r.Data[gameplay.TeamWestLandWorldKey] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx.Enqueue(peer.Account, proto.Push{OpCode: 2770034, Data: notice})
	if got := ctx.Drain(peerSession); len(got) != 0 {
		t.Fatal("departed member push", got)
	}
	// Same sequence is a receipt replay, not a second mutation.
	replay, err := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "teamWestLand", Operation: "explorePoint", Data: args})
	if err != nil || replay.Response.Code != nil {
		t.Fatal("replay", err, replay.Response.Code)
	}
	role, _ := s.LoadOrCreate(session.Account, nil)
	westScore, westEnergy := gameplay.Get(role, gameplay.Key(13005, 178004)), gameplay.Get(role, gameplay.Key(13005, 178002))
	_, err = s.Transaction(role.Account, nil, func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 101055), 37)
		r.Set(gameplay.Key(13005, 101052), 23)
		return e.Sync(r) // Normal user.login calls this before Role.Snapshot.
	})
	if err != nil {
		t.Fatal("normal login Sync", err)
	}
	role, _ = s.LoadOrCreate(session.Account, nil)
	loginSnapshot, err := role.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	loginAttrs := map[int64]int64{}
	for i := 0; i < len(loginSnapshot); i += 2 {
		loginAttrs[gameconfig.Number(loginSnapshot[i])] = gameconfig.Number(loginSnapshot[i+1])
	}
	if loginAttrs[gameplay.Key(13005, 178004)] != westScore || loginAttrs[gameplay.Key(13005, 178002)] != westEnergy || loginAttrs[gameplay.Key(13005, 101055)] != 0 || loginAttrs[gameplay.Key(13005, 101052)] != 23 {
		t.Fatal("normal login changed westland or unrelated balances")
	}
	_, err = s.Transaction(role.Account, nil, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101000), 100); return nil })
	if err != nil {
		t.Fatal(err)
	}
	seq++
	detailReply, err := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "activity", Operation: "detail", Data: map[string]any{"activityId": int64(867)}})
	if err != nil || detailReply.Response.Code != nil {
		t.Fatal("activity detail", err, detailReply.Response.Code)
	}
	detail := detailReply.Response.Data.(map[string]any)["activity"]
	seq++
	bought, err := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "activity", Operation: "buyMall", Data: map[string]any{"activityId": int64(867), "mallId": int64(2), "count": int64(1)}})
	if err != nil || bought.Response.Code != nil {
		t.Fatal("activity buyMall", err, bought.Response.Code)
	}
	refreshed := false
	for _, push := range bought.Pushes {
		if push.OpCode == 1002 {
			for _, entry := range push.Data.(map[string]any)["activityDataList"].([]any) {
				updated := entry.(map[string]any)
				if gameconfig.Number(updated["activityId"]) == 867 {
					beforeConfig := detail.(map[string]any)["detailConfig"].(map[string]any)
					afterConfig := updated["detailConfig"].(map[string]any)
					refreshed = len(afterConfig["md5"].(string)) == 64 && afterConfig["md5"] == beforeConfig["md5"]
				}
			}
		}
	}
	role, _ = s.LoadOrCreate(session.Account, nil)
	if !refreshed || gameplay.Get(role, gameplay.Key(13005, 101000)) != 80 {
		t.Fatal("purchase did not refresh local detail or charge currency")
	}
	fund := call("enter", nil).Response.Data.(map[string]any)["teamFundActivateReward"]
	result := map[string]any{"enter": entry, "explore": opened, "detail": detail, "fund": fund, "energyProjection": map[string]any{"count": gameplay.Get(role, gameplay.Key(13005, 178002)), "anchor": gameplay.Get(role, gameplay.Key(4005, 178002)), "cap": gameplay.Get(role, gameplay.Key(5005, 178002)), "interval": gameplay.Get(role, gameplay.Key(14005, 178002))}}
	b, _ := json.MarshalIndent(result, "", "  ")
	if err = os.WriteFile("../../../testdata/team-west-land-local.json", b, 0644); err != nil {
		t.Fatal(err)
	}
	// Recovery and exploration must consume a single world clock, including
	// persistence reopen. Use real exploration to spend, not a seeded balance.
	for i := 0; i < 12; i++ {
		role, _ = s.LoadOrCreate(session.Account, nil)
		if gameplay.Get(role, gameplay.Key(13005, 178002)) < 20 {
			break
		}
		view := call("exploreEnter", nil).Response.Data.(map[string]any)["view"].(map[string]any)
		front := view["currentChapter"].(map[string]any)["frontierPointIds"].([]int64)
		if len(front) == 0 {
			t.Fatal("no energy-consuming frontier")
		}
		call("explorePoint", map[string]any{"chapterId": int64(1), "pointId": front[0]})
	}
	role, _ = s.LoadOrCreate(session.Account, nil)
	spent := gameplay.Get(role, gameplay.Key(13005, 178002))
	if spent >= 20 {
		t.Fatal("failed to consume real exploration energy")
	}
	now += 1440
	recoverItem()
	role, _ = s.LoadOrCreate(session.Account, nil)
	if gameplay.Get(role, gameplay.Key(13005, 178002)) != spent+1 {
		t.Fatal("recovery did not add one configured tick")
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx.Store = s
	call("exploreEnter", nil)
	recoverItem()
	role, _ = s.LoadOrCreate(session.Account, nil)
	if gameplay.Get(role, gameplay.Key(13005, 178002)) != spent+1 {
		t.Fatal("reopen or exploration double recovery")
	}
	w, _ = s.LoadOrCreate(worldKey, nil)
	rules, err := gameplay.TeamWestLandBoundTeamRules(w)
	if err != nil {
		t.Fatal(err)
	}
	now = rules.End
	recoverItem()
	role, _ = s.LoadOrCreate(session.Account, nil)
	if gameplay.Get(role, gameplay.Key(13005, 178002)) != spent+1 {
		t.Fatal("ended activity changed inventory")
	}
}
