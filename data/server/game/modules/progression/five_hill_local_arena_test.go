package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFiveHillLocalArenaRealCollisionPersistsAndPushes(t *testing.T) {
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
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 1000)
		r.Set(gameplay.Key(2004, 5037), 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		r.Set(gameplay.Key(13005, 137014), 24)
		if er := e.Sync(r); er != nil {
			t.Fatal(er)
		}
		return r
	}
	ctx := &message.Context{Store: st, Engine: e, Initialize: init}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.RegisterHandlers(reg)
	seq := int64(0)
	call := func(s *message.Session, op string, obj map[string]any) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fiveHill", Operation: op, Data: obj})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s %+v %v", op, out.Response, er)
		}
		return out
	}
	sessions := []*message.Session{}
	for _, account := range []string{"five-hill-arena-one", "five-hill-arena-two"} {
		r, _ := st.LoadOrCreate(account, func() *storage.Role { return init(account) })
		s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
		sessions = append(sessions, s)
		call(s, "enterAct", map[string]any{"activityId": int64(863)})
		call(s, "enterMap", map[string]any{"activityId": int64(863), "mapId": int64(2)})
	}
	actor, peer := sessions[0], sessions[1]
	ctx.Drain(actor)
	ctx.Drain(peer)
	for i := 0; i < 24; i++ {
		call(actor, "roll", map[string]any{"activityId": int64(863), "mapId": int64(2), "points": int64(1)})
		saved, err := st.LoadOrCreate(actor.Account, nil)
		if err != nil || gameplay.Get(saved, gameplay.Key(11154, 2)) != 2000+int64(i) {
			t.Fatal("PVP roll must project its actual previous position", i, err)
		}
	}
	// Map and collision originate only from real enter/roll; no private archive,
	// position, score, or combat outcome is installed by this test.
	firstPushes := ctx.Drain(actor)
	foundFight, foundSettle := false, false
	for _, push := range firstPushes {
		if push.OpCode == 50370102 {
			foundFight = true
			wire, _ := json.Marshal(push.Data)
			var native map[string]any
			if json.Unmarshal(wire, &native) != nil || native["fightResult"] == nil {
				t.Fatal("native fight payload missing")
			}
		}
		if push.OpCode == 50370108 {
			foundSettle = true
		}
	}
	if !foundFight || !foundSettle {
		t.Fatal("real PVP fight/settlement pushes missing")
	}
	replay, er := reg.Dispatch(actor, proto.Request{Sequence: seq, Module: "fiveHill", Operation: "roll", Data: map[string]any{"activityId": int64(863), "mapId": int64(2), "points": int64(1)}})
	if er != nil || replay.Response.Code != nil || len(ctx.Drain(actor)) != 0 {
		t.Fatal("receipt replay duplicated PVP push", er)
	}
	for _, s := range sessions {
		logs := call(s, "getFightLogList", map[string]any{"activityId": int64(863)})
		if logs.Response.Data == nil {
			t.Fatal("missing generated fight record")
		}
	}
	r, _ := st.LoadOrCreate(actor.Account, func() *storage.Role { return init(actor.Account) })
	if gameplay.Get(r, gameplay.Key(13005, 137014)) != 0 {
		t.Fatal("selected dice was not consumed exactly once")
	}
	world := "\x00system/five-hill/863/1"
	w, _ := st.LoadOrCreate(world, nil)
	var archive gameplay.FiveHillFightArchive
	if json.Unmarshal(w.Data[gameplay.FiveHillFightArchiveKey], &archive) != nil || len(archive.Records[actor.RoleID]) != 1 || len(archive.Records[peer.RoleID]) != 1 {
		t.Fatal("both sides actual archive missing")
	}
	replayID := archive.Records[actor.RoleID][0].ReportID
	seq++
	replayOut, er := reg.Dispatch(actor, proto.Request{Sequence: seq, Module: "fightReplay", Operation: "queryReplay", Data: map[string]any{"uuid": replayID}})
	if er != nil || replayOut.Response.Code != nil {
		t.Fatal("real arena replay route", replayOut, er)
	}
	outsider, _ := st.LoadOrCreate("five-hill-arena-outsider", func() *storage.Role { return init("five-hill-arena-outsider") })
	seq++
	denied, er := reg.Dispatch(&message.Session{Account: outsider.Account, RoleID: outsider.ID, Authenticated: true}, proto.Request{Sequence: seq, Module: "fightReplay", Operation: "queryReplay", Data: map[string]any{"uuid": replayID}})
	if er != nil || denied.Response.Code == nil {
		t.Fatal("arena outsider replay allowed", er)
	}
	before := string(w.Data[gameplay.FiveHillFightArchiveKey])
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx.Store = st
	w, _ = st.LoadOrCreate(world, nil)
	if before != string(w.Data[gameplay.FiveHillFightArchiveKey]) {
		t.Fatal("arena archive lost on reopen")
	}
	call(peer, "enterAct", map[string]any{"activityId": int64(863)})
	peerRole, _ := st.LoadOrCreate(peer.Account, func() *storage.Role { return init(peer.Account) })
	if gameplay.Get(peerRole, 17154) == 0 && gameplay.Get(peerRole, 19154) == 0 {
		t.Fatal("defender pending result not projected")
	}
	var loser *message.Session
	for _, s := range sessions {
		call(s, "enterAct", map[string]any{"activityId": int64(863)})
		r, _ := st.LoadOrCreate(s.Account, nil)
		if gameplay.Get(r, 17154) > 0 {
			loser = s
		}
	}
	if loser == nil {
		t.Fatal("real collision has no loser")
	}
	now = now.Add(59 * time.Second)
	seq++
	tooEarly, er := reg.Dispatch(loser, proto.Request{Sequence: seq, Module: "fiveHill", Operation: "revive", Data: map[string]any{"activityId": int64(863)}})
	if er != nil || tooEarly.Response.Code == nil {
		t.Fatal("early revival allowed", er)
	}
	now = now.Add(time.Second)
	call(loser, "revive", map[string]any{"activityId": int64(863)})
	call(loser, "roll", map[string]any{"activityId": int64(863), "mapId": int64(1)})
}
