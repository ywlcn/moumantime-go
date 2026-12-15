package progression

import (
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	rolemodule "shiguang/game/modules/role"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFeastNativeRoutesPreferencesAndProducer(t *testing.T) {
	cfg, er := gameconfig.Load("../../../pkg/gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	st, _ := storage.New(t.TempDir())
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	r, er := st.Transaction("feast-native", func() *storage.Role { return user.Initial("feast-native") }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8013), 1); r.Set(1061, 1); return nil })
	if er != nil {
		t.Fatal(er)
	}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerFeastWorld(reg, "feast-native-world")
	(&rolemodule.Module{Context: ctx}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	dispatch := func(mod, op string, data any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	call := func(op string, x map[string]any) message.Result {
		if x == nil {
			x = map[string]any{}
		}
		x["activityId"] = 854
		return dispatch("feast", op, x)
	}
	for _, op := range []string{"enter", "banquetList", "levelUp", "plant", "clear", "harvest", "assist", "visitArea", "assistList", "speedUp", "unlockAreaSlot", "cook", "submitOrder", "cancelOrder", "getSettings", "saveSettings", "startAuto", "endAuto", "joinBanquet", "oneKeyJoinBanquet", "hostBanquet", "prepareBanquet", "quickBanquet", "visitBanquet", "reportBanquet", "getTypeTitle"} {
		if call(op, map[string]any{"unknown": 1}).Response.Code == nil {
			t.Fatal("extra field accepted", op)
		}
	}
	for _, op := range []string{"enter", "banquetList", "assistList", "getSettings"} {
		if out := call(op, nil); out.Response.Code != nil {
			t.Fatal(op, out)
		}
	}
	if out := call("plant", map[string]any{"slotIdList": []any{101}, "cropIdList": []any{172101}}); out.Response.Code != nil {
		t.Fatal(out)
	}
	// Encode a fresh enter response, not the JSON-normalized retry receipt.
	raw, err := msgpack.Marshal(call("enter", nil).Response)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = msgpack.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	data := wire["data"].(map[string]any)
	for field, keys := range map[string][]string{
		"cellDataList":  {"slotId", "cropId", "startTime", "finishTime", "assistedCount", "canAssist"},
		"orderDataList": {"slotId", "needItem", "npc", "quality", "lv"},
	} {
		rows := data[field].([]any)
		if field == "orderDataList" && len(rows) == 0 {
			continue // Orders are not yet unlocked at the initial farm level.
		}
		if len(rows) == 0 {
			t.Fatalf("empty wire fixture %s", field)
		}
		row := rows[0].(map[string]any)
		for _, key := range keys {
			if _, ok := row[key]; !ok {
				t.Fatalf("%s missing %s: %v", field, key, row)
			}
		}
	}
	if out := call("speedUp", map[string]any{"slotIdList": []any{101}, "countList": []any{1}}); out.Response.Code != nil {
		t.Fatal(out)
	}
	out := call("harvest", map[string]any{"slotIdList": []any{101}})
	if out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call("harvest", map[string]any{"slotIdList": []any{101}}); out.Response.Code == nil {
		t.Fatal("empty plot harvest succeeded")
	}
	if out := call("plant", map[string]any{"slotIdList": []any{102}, "cropIdList": []any{172101}}); out.Response.Code != nil {
		t.Fatal(out)
	}
	now := e.Now().Add(20 * time.Minute)
	e.Now = func() time.Time { return now }
	out = call("harvest", map[string]any{"slotIdList": []any{102}})
	if out.Response.Code != nil {
		t.Fatal(out)
	}
	upgraded := false
	for _, push := range out.Pushes {
		if push.OpCode == 26200705 {
			raw, er := msgpack.Marshal(push)
			if er != nil {
				t.Fatal(er)
			}
			var wire map[string]any
			if er = msgpack.Unmarshal(raw, &wire); er != nil {
				t.Fatal(er)
			}
			info := wire["data"].(map[string]any)["infoList"].([]any)
			if len(info) != 1 {
				t.Fatal("unexpected upgrade count", info)
			}
			level, ok := message.Integer(info[0].(map[string]any)["level"])
			upgraded = ok && level == 2
		}
	}
	if !upgraded {
		t.Fatal("native harvest did not produce automatic level-up push", out)
	}
	if out := dispatch("role", "updateDt", []any{int64(21316), int64(11), int64(22316), int64(11), int64(15316), true}); out.Response.Code != nil {
		t.Fatal("native preference", out)
	}
	if out := dispatch("role", "updateDt", []any{int64(10316), int64(999999)}); out.Response.Code == nil {
		t.Fatal("forged feast score")
	}
	got, _ := st.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	if gameplay.Get(got, gameplay.Key(13005, 172101)) != 2 || gameplay.Get(got, 5316) != 2 {
		t.Fatal("real crop not persisted")
	}
}
