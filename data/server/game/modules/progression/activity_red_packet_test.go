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

func TestActivityRedPacketRoutes(t *testing.T) {
	cfg, er := gameconfig.Load("../../../pkg/gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	st, er := storage.New(t.TempDir())
	if er != nil {
		t.Fatal(er)
	}
	defer st.Close()
	r := user.Initial("activity-packet-route")
	r.Set(1061, 1)
	r.Set(gameplay.Key(2004, 8031), 1)
	r.Set(gameplay.Key(1023, 103000), 1)
	r.Set(gameplay.Key(5023, 103000), 1)
	r.Set(gameplay.Key(13005, 129004), 30)
	if _, er = e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103000)}); er != nil {
		t.Fatal(er)
	}
	if _, er = e.CastSword(r, "start", gameconfig.Row{}); er != nil {
		t.Fatal(er)
	}
	var state map[string]any
	json.Unmarshal(r.Data["cast-sword:v1"], &state)
	entity := state["Entity"].(map[string]any)
	paint := entity["paint"].([]any)
	for i := range paint {
		paint[i] = map[string]any{"level": 0, "favorHeart": 0}
	}
	paint[0] = map[string]any{"level": 10, "favorHeart": 0}
	paint[1] = map[string]any{"level": 10, "favorHeart": 0}
	raw, _ := json.Marshal(state)
	r.Data["cast-sword:v1"] = raw
	st.LoadOrCreate(r.Account, func() *storage.Role { return r })
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	m.registerCastSword(reg)
	m.registerActivityRedPacket(reg, unionAccount)
	m.registerChat(reg)
	observer := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	for i, wire := range []string{"3-839", "1005-839"} {
		res, err := reg.Dispatch(observer, proto.Request{Sequence: int64(100 + i), Module: "chat", Operation: "pull", Data: map[string]any{"roomId": wire}})
		if err != nil || res.Response.Code != nil {
			t.Fatal("observer subscribe", res, err)
		}
	}
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(mod, op string, data any, good bool) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: data})
		if er != nil || (out.Response.Code == nil) != good {
			t.Fatalf("%s %+v %v", op, out.Response, er)
		}
		return out
	}
	out := call("castSword", "move", map[string]any{"activityId": 839, "direction": 3}, true)
	packet := ""
	for _, p := range out.Pushes {
		if p.OpCode == 140 {
			rows := p.Data.(map[string]any)["stateList"].([]any)
			if len(rows) != 1 {
				t.Fatal("producer state missing")
			}
			packet = rows[0].(map[string]any)["id"].(string)
		}
	}
	if packet == "" {
		t.Fatal("packet missing")
	}
	pushes, err := m.pollChat(observer)
	if err != nil || len(pushes) != 1 || pushes[0].OpCode != 111 || len(pushes[0].Data.(map[string]any)["dataList"].([]gameplay.ChatMessage)) != 2 {
		t.Fatal("observer did not receive chat and marquee", pushes, err)
	}
	if pushes, err = m.pollChat(observer); err != nil || len(pushes) != 0 {
		t.Fatal("observer duplicate delivery", pushes, err)
	}
	for _, wire := range []string{"3-839", "1005-839"} {
		scope, err := e.ChatScope(r, wire)
		if err != nil {
			t.Fatal(err)
		}
		room, err := st.LoadOrCreate(scope, func() *storage.Role { return gameplay.ChatInitial(scope) })
		if err != nil {
			t.Fatal(err)
		}
		rows, _, err := gameplay.ChatRead(room, 0)
		if err != nil || len(rows) != 1 || rows[0].RoomID != wire || rows[0].ExtraParams != packet {
			t.Fatal("native packet announcement missing", wire, rows, err)
		}
	}
	req := map[string]any{"activityId": 839, "id": packet}
	call("activityRedPacket", "open", req, true)
	out = call("activityRedPacket", "draw", req, true)
	if out.Response.Data.(map[string]any)["ret"] != int64(0) {
		t.Fatal(out)
	}
	out, er = reg.Dispatch(s, proto.Request{Sequence: seq, Module: "activityRedPacket", Operation: "draw", Data: req})
	if er != nil || out.Response.Code != nil {
		t.Fatal("retry")
	}
	out = call("activityRedPacket", "draw", req, true)
	if out.Response.Data.(map[string]any)["ret"] != int64(146) {
		t.Fatal("already received contract")
	}
	call("activityRedPacket", "open", map[string]any{"activityId": 840, "id": packet}, false)
	call("activityRedPacket", "open", map[string]any{"activityId": 839, "id": []any{packet}}, false)
}
