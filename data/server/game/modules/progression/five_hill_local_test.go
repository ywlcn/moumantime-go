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

func TestFiveHillLocalProductionJourneyPersists(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.ID = 901
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 5037), 1)
		return r
	}
	ctx := &message.Context{Store: st, Engine: engine, Initialize: init}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerFiveHillLocal(reg)
	m.registerFiveHillEventRecords(reg)
	m.registerFiveHillAskHelp(reg)
	s := &message.Session{Account: "five-hill-local-production", RoleID: 901, Authenticated: true}
	seq := int64(0)
	call := func(op string, obj map[string]any) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fiveHill", Operation: op, Data: obj})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s: %+v %v", op, out.Response, er)
		}
		return out
	}
	call("enterAct", map[string]any{"activityId": int64(863)})
	call("enterMap", map[string]any{"activityId": int64(863), "mapId": int64(1)})
	r, err := st.LoadOrCreate(s.Account, func() *storage.Role { return init(s.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 137012)) != 15 {
		t.Fatal("production entry did not seed energy")
	}
	roll := call("roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": nil, "highFlag": false})
	rollSeq := seq
	duplicate, er := reg.Dispatch(s, proto.Request{Sequence: rollSeq, Module: "fiveHill", Operation: "roll", Data: map[string]any{"activityId": int64(863), "mapId": int64(1), "points": nil, "highFlag": false}})
	if er != nil || duplicate.Response.Code != nil {
		t.Fatal("receipt replay", er)
	}
	if roll.Response.Data == nil {
		t.Fatal("missing native movement")
	}
	// This fixed player/period seed lands on a reward tile (no test map injection).
	call("executeEvent", map[string]any{"activityId": int64(863)})
	call("getFiveHillLogList", map[string]any{"activityId": int64(863)})
	before, err := st.LoadOrCreate(s.Account, func() *storage.Role { return init(s.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(before, gameplay.Key(13005, 137012)) != 14 || gameplay.Get(before, gameplay.Key(13005, 145001)) != 1 {
		t.Fatal("real spend/reward mismatch", before.Attributes)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx.Store = st
	after, err := st.LoadOrCreate(s.Account, func() *storage.Role { return init(s.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(after, gameplay.Key(13005, 137012)) != 14 || gameplay.Get(after, gameplay.Key(13005, 145001)) != 1 {
		t.Fatal("journey lost on reopen")
	}
	call("enterMap", map[string]any{"activityId": int64(863), "mapId": int64(1)})
	now = now.Add(30 * time.Minute)
	call("enterAct", map[string]any{"activityId": int64(863)})
	after, _ = st.LoadOrCreate(s.Account, func() *storage.Role { return init(s.Account) })
	if gameplay.Get(after, gameplay.Key(13005, 137012)) != 15 {
		t.Fatal("native energy recovery missing")
	}
	// Obtain every exchange fragment through a production event. Advancing only
	// the injected test clock lets the configured energy recover naturally.
	for i := 0; i < 99; i++ {
		now = now.Add(time.Hour)
		view := call("enterMap", map[string]any{"activityId": int64(863), "mapId": int64(1)})
		_ = view
		move := call("roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": nil, "highFlag": false})
		data := move.Response.Data.(map[string]any)
		pos := data["targetPos"].(int64)
		index := pos % 1000
		if index%7 == 0 && index != 0 {
			call("doAction", map[string]any{"activityId": int64(863), "actionList": []any{int64(1)}})
		} else if index%5 == 0 && index != 0 {
			call("doAction", map[string]any{"activityId": int64(863), "actionList": []any{int64(3)}})
		}
		call("executeEvent", map[string]any{"activityId": int64(863)})
	}
	_, err = st.Transaction(s.Account, func() *storage.Role { return init(s.Account) }, func(r *storage.Role) error {
		if gameplay.Get(r, gameplay.Key(13005, 145001)) != 100 {
			return gameplay.Deny("fragment production mismatch")
		}
		_, er := engine.GenericActivityCommand(r, 863, "buyMall", map[string]any{"mallId": int64(863001), "count": int64(1)})
		return er
	})
	if err != nil {
		t.Fatal("real skin exchange", err)
	}
	after, _ = st.LoadOrCreate(s.Account, func() *storage.Role { return init(s.Account) })
	if gameplay.Get(after, gameplay.Key(13005, 145001)) != 0 || gameplay.Get(after, gameplay.Key(13005, 144001)) != 1 {
		t.Fatal("exchange did not consume actual earned fragments")
	}
}
