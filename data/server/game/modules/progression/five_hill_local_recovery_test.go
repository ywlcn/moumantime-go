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

func TestFiveHillLocalNativeRecoverySharesJourneyClock(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.ID = 901
		r.Set(gameplay.Key(2004, 5037), 1)
		return r
	}
	ctx := &message.Context{Store: st, Engine: e, Initialize: init}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	s := &message.Session{Account: "five-hill-native-clock", RoleID: 901, Authenticated: true}
	seq := int64(0)
	call := func(module, op string, obj map[string]any) {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: module, Operation: op, Data: obj})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s.%s: %+v %v", module, op, out.Response, er)
		}
	}
	read := func() *storage.Role {
		r, er := st.LoadOrCreate(s.Account, func() *storage.Role { return init(s.Account) })
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	recover := func() { call("item", "recoverItem", map[string]any{"tid": int64(137012)}) }
	recover()
	now = now.Add(time.Hour)
	recover()
	if gameplay.Get(read(), gameplay.Key(13005, 137012)) != 0 {
		t.Fatal("recovery created initial activity energy")
	}
	if gameplay.Get(read(), gameplay.Key(4005, 137012)) != now.Unix() {
		t.Fatal("native recovery clock not acknowledged")
	}
	call("fiveHill", "enterAct", map[string]any{"activityId": int64(863)})
	call("fiveHill", "roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": nil})
	call("fiveHill", "executeEvent", map[string]any{"activityId": int64(863)})
	if gameplay.Get(read(), gameplay.Key(13005, 137012)) != 14 {
		t.Fatal("roll did not consume real energy")
	}
	now = now.Add(1799 * time.Second)
	recover()
	if gameplay.Get(read(), gameplay.Key(13005, 137012)) != 14 {
		t.Fatal("early recovery")
	}
	now = now.Add(time.Second)
	recover()
	call("fiveHill", "enterAct", map[string]any{"activityId": int64(863)})
	recover()
	if gameplay.Get(read(), gameplay.Key(13005, 137012)) != 15 {
		t.Fatal("recover endpoint and activity doubled regeneration")
	}
	now = now.Add(time.Hour)
	recover()
	anchor := gameplay.Get(read(), gameplay.Key(4005, 137012))
	if anchor != now.Unix() {
		t.Fatal("full energy clock retained stale recovery credit")
	}
	call("fiveHill", "roll", map[string]any{"activityId": int64(863), "mapId": int64(1), "points": nil})
	recover()
	if gameplay.Get(read(), gameplay.Key(13005, 137012)) != 14 {
		t.Fatal("full-cap old credit refunded just-spent energy")
	}
	if cfg.Get("Item", 137015).N("effect") != 0 {
		t.Fatal("PVP energy semantics changed")
	}
}
