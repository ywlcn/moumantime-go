package progression

import (
	"context"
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

func TestRocketMakeRegisteredConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	account := "rocket-native-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(5001, 29)
		r.Set(gameplay.Key(13005, 181002), 3)
		r.Set(gameplay.Key(1022, 102001), true)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(2004, 8034)) == 0 {
		t.Fatal("natural unlock")
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerRocketMake(reg, "rocket-wire-world")
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	seq := int64(0)
	call := func(name, op string, data map[string]any, want bool) map[string]any {
		seq++
		data["activityId"] = int64(841)
		q := proto.Request{Sequence: seq, Module: "rocketMake", Operation: op, Data: data}
		out, er := reg.Dispatch(session, q)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", name, out.Response, er)
		}
		frames[name] = out.Response.Data
		if !want {
			return nil
		}
		v, ok := out.Response.Data.(map[string]any)
		if !ok {
			t.Fatal("not object", op)
		}
		if op == "make" || op == "launch" || op == "board" || op == "settle" {
			again, er := reg.Dispatch(session, q)
			if er != nil || again.Response.Code != nil {
				t.Fatal("replay", er)
			}
		}
		return v
	}
	call("enter", "enter", map[string]any{}, true)
	made := call("make", "make", map[string]any{"count": int64(1)}, true)
	id := made["makeIdList"].([]int64)[0]
	call("setting", "setting", map[string]any{"message": "准备启航", "suitQualityList": []any{int64(4), int64(5), int64(6)}}, true)
	launch := call("launch", "launch", map[string]any{"itemId": 181002 + id}, true)
	launchID := launch["rocket"].(map[string]any)["launchId"].(int64)
	call("list", "rocketList", map[string]any{"page": int64(1), "emptyOnly": true, "suitQualityList": []any{}}, true)
	call("loginRedDot", "rocketList", map[string]any{"page": int64(1), "emptyOnly": true, "suitQualityList": []any{}, "quality": int64(0)}, true)
	call("unsupportedQuality", "rocketList", map[string]any{"page": int64(1), "emptyOnly": true, "suitQualityList": []any{}, "quality": int64(4)}, false)
	call("invalidQuality", "rocketList", map[string]any{"page": int64(1), "emptyOnly": true, "suitQualityList": []any{}, "quality": "0"}, false)
	call("search", "rocketSearch", map[string]any{"playerId": r.ID}, true)
	call("info", "rocketInfo", map[string]any{"launchId": launchID}, true)
	call("group", "groupInfo", map[string]any{}, true)
	call("board", "board", map[string]any{"launchId": launchID, "seatIndex": int64(0), "giantId": int64(102001), "spacesuitId": 181015 + (id-1)/4}, true)
	call("occupied", "board", map[string]any{"launchId": launchID, "seatIndex": int64(0), "giantId": int64(102001), "spacesuitId": 181015 + (id-1)/4}, false)
	call("earlyUrgent", "urgent", map[string]any{"launchId": launchID}, false)
	call("earlySettle", "settle", map[string]any{}, true)
	now = now.Add(3660 * time.Second)
	if err = advanceRocketTimer(context.Background(), m.Context, "rocket-wire-world"); err != nil {
		t.Fatal(err)
	}
	call("settle", "settle", map[string]any{}, true)
	call("records", "recordList", map[string]any{}, true)
	call("badCount", "make", map[string]any{"count": "1"}, false)
	// Original urgent producer is a system passenger, never an invented player.
	_, end, _, _ := e.RocketWindow()
	now = time.Unix(end-600, 0)
	made = call("make2", "make", map[string]any{"count": int64(1)}, true)
	id = made["makeIdList"].([]int64)[0]
	launch = call("launch2", "launch", map[string]any{"itemId": 181002 + id}, true)
	call("urgent", "urgent", map[string]any{"launchId": launch["rocket"].(map[string]any)["launchId"]}, true)
	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := e.RocketNoticeScope(r)
	if err != nil {
		t.Fatal(err)
	}
	room, err := st.LoadOrCreate(scope, func() *storage.Role { return gameplay.ChatInitial(scope) })
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := gameplay.ChatRead(room, 0)
	if err != nil || len(rows) != 4 {
		t.Fatal("launch/settle notices duplicated or lost", rows, err)
	}
	if rows[0].ContentType != 28 || rows[0].RoomID != "1005-841" || rows[1].Content[:2] != "2|" {
		t.Fatal("native rocket notice shape", rows)
	}
	if _, er := e.ChatSend(room, r, "1005-841", "forged", 1); !gameplay.IsRefusal(er) {
		t.Fatal("system room writable", er)
	}
	m.registerChat(reg)
	observer := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	pulled, er := reg.Dispatch(observer, proto.Request{Sequence: 100, Module: "chat", Operation: "pull", Data: map[string]any{"roomId": "1005-841"}})
	if er != nil || pulled.Response.Code != nil || len(pulled.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 4 {
		t.Fatal("reconnected notice consumer", pulled, er)
	}
	frames["attributes"], err = r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(frames)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("../../../../artifacts/fast-d-rocket-make-candidate/wire.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
}
