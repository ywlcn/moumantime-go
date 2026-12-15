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

func TestBudoLocalRegistryGeneratedArchiveReplayAndDetail(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 1000)
		r.Set(gameplay.Key(2004, 5070), 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		if er := engine.Sync(r); er != nil {
			t.Fatal(er)
		}
		return r
	}
	ctx := &message.Context{Store: st, Engine: engine, Initialize: init}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sessions := []*message.Session{}
	seq := int64(0)
	call := func(s *message.Session, mod, op string, obj map[string]any) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: obj})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s.%s %+v %v", mod, op, out.Response, er)
		}
		return out
	}
	for i := 0; i < 8; i++ {
		account := fmt.Sprintf("budo-real-route-%d", i)
		r, er := st.LoadOrCreate(account, func() *storage.Role { return init(account) })
		if er != nil {
			t.Fatal(er)
		}
		s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
		sessions = append(sessions, s)
		call(s, "budo", "enter", map[string]any{"activityId": int64(864)})
	}
	actor := sessions[0]
	call(actor, "budo", "battle", map[string]any{"activityId": int64(864), "areaId": int64(1), "branchId": int64(1), "targetId": sessions[1].RoleID, "costNum": int64(0)})
	call(actor, "budo", "report", map[string]any{"activityId": int64(864)})
	r, _ := st.LoadOrCreate(actor.Account, func() *storage.Role { return init(actor.Account) })
	detail, err := engine.GenericActivityDetail(r, 864)
	if err != nil {
		t.Fatal(err)
	}
	dc := detail.(map[string]any)["detailConfig"].(map[string]any)
	var unique map[string][]map[string]any
	if json.Unmarshal([]byte(dc["uniqueConfig"].(string)), &unique) != nil || len(unique["timeConfigList"]) != 18 {
		t.Fatal("native time config missing")
	}
	begin := int64(unique["timeConfigList"][0]["beginTime"].(float64)) - 86400
	now = time.Unix(begin+86400+3601, 0)
	forecast := call(actor, "budo", "guessBase", map[string]any{"activityId": int64(864), "stage": int64(1)})
	round := forecast.Response.Data.(map[string]any)["guessList"].([]any)[0].(map[string]any)
	candidates := round["roleInfoList"].([]any)
	if len(candidates) != 4 {
		t.Fatal("real forecast candidates missing")
	}
	choices := []any{candidates[0].(map[string]any)["roleId"], candidates[1].(map[string]any)["roleId"]}
	call(actor, "budo", "myGuess", map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(1), "myGuessInfo": choices})
	call(actor, "budo", "supportBase", map[string]any{"activityId": int64(864), "stage": int64(1)})
	call(actor, "budo", "mySupport", map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(1), "mySupportInfo": int64(0)})
	seq++
	refused, er := reg.Dispatch(actor, proto.Request{Sequence: seq, Module: "budo", Operation: "mySupport", Data: map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(1), "mySupportInfo": int64(0)}})
	if er != nil || refused.Response.Code == nil {
		t.Fatal("support paid twice", er)
	}
	now = time.Unix(begin+86400+4*3600+1, 0)
	// Claim itself advances the production schedule; no test settlement injection.
	claim := call(actor, "budo", "guessReward", map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(1)})
	if claim.Response.Data.(gameplay.BudoGuessRewardResult).RightNum != 2 {
		t.Fatal("forecast settlement did not use actual winners")
	}
	seq++
	refused, er = reg.Dispatch(actor, proto.Request{Sequence: seq, Module: "budo", Operation: "guessReward", Data: map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(1)}})
	if er != nil || refused.Response.Code == nil {
		t.Fatal("forecast reward claimed twice", er)
	}
	now = time.Unix(begin+5*86400, 0)
	final := call(actor, "budo", "finalEnter", map[string]any{"activityId": int64(864)})
	if len(final.Response.Data.(map[string]any)["matchList"].([]any)) != 7 {
		t.Fatal("native final bracket incomplete")
	}
	call(actor, "budo", "rank", map[string]any{"activityId": int64(864), "stage": int64(1), "rankType": int64(1)})
	for _, stage := range []int64{1, 2} {
		rank := call(actor, "budo", "eliminatorRank", map[string]any{"activityId": int64(864), "stage": stage, "branchInfo": map[string]any{"areaId": int64(1), "branchId": int64(1)}})
		rows := rank.Response.Data.(map[string]any)["rankInfo"].([]any)
		seen := map[int64]bool{}
		for _, raw := range rows {
			for _, id := range raw.(map[string]any)["list"].([]int64) {
				if id <= 0 || seen[id] {
					t.Fatal("duplicate or fabricated ranking participant")
				}
				seen[id] = true
			}
		}
		if len(seen) != 8 {
			t.Fatal("real ranking dropped participant", stage, len(seen))
		}
	}
	w, _ := st.LoadOrCreate("\x00system/budo/864/1", nil)
	var tournament gameplay.BudoLocalTournament
	if err = json.Unmarshal(w.Data[gameplay.BudoLocalKey], &tournament); err != nil {
		t.Fatal(err)
	}
	call(actor, "budo", "finalRank", map[string]any{"activityId": int64(864), "session": tournament.Session})
	replay := ""
	for id := range tournament.Replays {
		replay = id
		break
	}
	if replay == "" {
		t.Fatal("no generated battle replay")
	}
	call(actor, "fightReplay", "queryReplay", map[string]any{"uuid": replay})
	stranger, _ := st.LoadOrCreate("budo-outsider", func() *storage.Role { return init("budo-outsider") })
	seq++
	out, err := reg.Dispatch(&message.Session{Account: stranger.Account, RoleID: stranger.ID, Authenticated: true}, proto.Request{Sequence: seq, Module: "fightReplay", Operation: "queryReplay", Data: map[string]any{"uuid": replay}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("outsider replay allowed", err)
	}
	before, err := st.LoadOrCreate(actor.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	coins := gameplay.Get(before, gameplay.Key(13005, 101000))
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	actor = &message.Session{Account: actor.Account, RoleID: actor.RoleID, Authenticated: true}
	call(actor, "budo", "enter", map[string]any{"activityId": int64(864)})
	call(actor, "budo", "finalRank", map[string]any{"activityId": int64(864), "session": tournament.Session})
	call(actor, "fightReplay", "queryReplay", map[string]any{"uuid": replay})
	seq++
	duplicate, er := reg.Dispatch(actor, proto.Request{Sequence: seq, Module: "budo", Operation: "guessReward", Data: map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(1)}})
	if er != nil || duplicate.Response.Code == nil {
		t.Fatal("reconnected claimant received duplicate reward", er)
	}
	after, err := st.LoadOrCreate(actor.Account, nil)
	if err != nil || gameplay.Get(after, gameplay.Key(13005, 101000)) != coins {
		t.Fatal("reopen changed earned currency", err)
	}
	t.Log("8 real registrations -> battle/report -> forecast/support -> generated settlement/claim -> final tree/replay -> store reopen/new session -> preserved reward and duplicate refusal")
}
