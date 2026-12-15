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

func TestZhuoluNativeRoutesAndDirtyPreferences(t *testing.T) {
	cfg, er := gameconfig.Load("../../../pkg/gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	st, _ := storage.New(t.TempDir())
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	r, er := st.Transaction("zhuolu-native", func() *storage.Role { return user.Initial("zhuolu-native") }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6127), 1); r.Set(1061, 1); return nil })
	if er != nil {
		t.Fatal(er)
	}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerZhuoluWorld(reg, "zhuolu-native-world")
	(&Module{Context: ctx}).registerConsumables(reg)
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
	call := func(op string, x any) message.Result { return dispatch("battleOfZhuolu", op, x) }
	if out := dispatch("item", "recoverItem", map[string]any{"tid": int64(167002)}); out.Response.Code != nil {
		t.Fatal(out)
	}
	for _, op := range []string{"getUserData", "recruit", "openPos", "crusade", "wearEquip", "lockEquip", "recycleEquip", "upgradeEquip", "equipClear", "resetPos", "makeBuffItem", "useItem", "seeRankEquip"} {
		if call(op, map[string]any{"unexpected": 1}).Response.Code == nil {
			t.Fatal("invalid fields accepted", op)
		}
	}
	if out := call("getUserData", nil); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call("recruit", map[string]any{}); out.Response.Code != nil {
		t.Fatal(out)
	} else {
		// Exercise the actual wire encoder: JSON receipts alone conceal missing
		// MessagePack tags on the fresh response's nested equipment structs.
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		var wire map[string]any
		if err = msgpack.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		data := wire["data"].(map[string]any)
		checkEquip := func(value any) {
			t.Helper()
			rows := value.([]any)
			if len(rows) != 1 {
				t.Fatal("missing recruited equipment", rows)
			}
			equip := rows[0].(map[string]any)
			id, ok := message.Integer(equip["equipId"])
			unique, valid := message.Integer(equip["uniqueId"])
			if !ok || !valid || unique != 1 || id != 167100 {
				t.Fatal("client cannot resolve equipment", equip)
			}
			for _, key := range []string{"level", "baseLevel", "lock", "param"} {
				if _, ok := equip[key]; !ok {
					t.Fatal("missing client equipment field", key, equip)
				}
			}
		}
		checkEquip(data["equip"])
		checkEquip(data["reward"].([]any)[0].(map[string]any)["equip"])
	}
	if out := call("wearEquip", map[string]any{"uniqueId": 1, "index": 12}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call("crusade", map[string]any{}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call("wearEquip", map[string]any{"uniqueId": 0, "index": 12}); out.Response.Code != nil {
		t.Fatal("native drag out unequip", out)
	}
	if out := call("lockEquip", map[string]any{"uniqueId": 1, "lock": true}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := call("recycleEquip", map[string]any{"uniqueId": []any{1}}); out.Response.Code == nil {
		t.Fatal("locked recycled")
	}
	call("lockEquip", map[string]any{"uniqueId": 1, "lock": false})
	if out := call("recycleEquip", map[string]any{"uniqueId": []any{1}}); out.Response.Code != nil {
		t.Fatal("native array recycle", out)
	}
	if out := call("seeRankEquip", map[string]any{"userId": r.ID, "serverId": 1}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out := dispatch("role", "updateDt", []any{int64(1305), true, int64(2305), false, int64(5305), true, int64(6305), int64(856)}); out.Response.Code != nil {
		t.Fatal("preferences", out)
	}
	if out := dispatch("role", "updateDt", []any{int64(7305), int64(1000000)}); out.Response.Code == nil {
		t.Fatal("forged earned coins")
	}
	if out := call("getUserData", nil); out.Response.Code != nil {
		t.Fatal("refusal disconnected session", out)
	}
}
