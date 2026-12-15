package progression

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"

	"github.com/vmihailenco/msgpack/v5"
)

func TestPloyDevelopmentRoutesAndWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerPloyDevelopment(reg)
	account := "ploy-wire-test"
	actor, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5005), 1)
		items, curves := cfg.Constants.A("PLOY_SLOT_LEVEL_UP_COST_ID"), cfg.Constants.A("PLOY_SLOT_LEVEL_UP_COST_LV_TID")
		for i, raw := range items {
			cost, err := e.CurveValue(gameconfig.Number(curves[i]), 1)
			if err != nil {
				return err
			}
			r.Set(gameplay.Key(13005, gameconfig.Number(raw)), cost)
		}
		return e.GrantPloy(r, gameplay.NewAward(), 123000, 8)
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	wires := map[string]string{}
	snapshot := func(key string) {
		t.Helper()
		r, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
		if err != nil {
			t.Fatal(err)
		}
		items, err := e.PloySnapshot(r)
		if err != nil {
			t.Fatal(err)
		}
		b, err := msgpack.Marshal(proto.Response{Sequence: 41, Data: items})
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(b)
	}
	snapshot("initial")
	call := func(op string, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 41, Module: "ploy", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out, err)
		}
		if want {
			if op == "combinePloy" || op == "batchCombinePloy" {
				for _, push := range out.Pushes {
					if push.OpCode == 50050001 {
						t.Fatal("self-mutating response also sends full inventory to its source window")
					}
				}
				found := false
				for _, push := range out.PeerPushes {
					if push.OpCode == 50050001 {
						found = true
					}
				}
				if !found {
					t.Fatal("missing peer strategy inventory snapshot")
				}
			}
			b, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(b)
		}
		return out
	}
	call("combinePloy", map[string]any{"tid": 123000, "level": 1.5}, false)
	call("equipPloy", map[string]any{"tid": 123000, "level": 2}, false)
	call("combinePloy", map[string]any{"tid": 123000, "level": 1}, true)
	snapshot("afterCombine")
	call("batchCombinePloy", nil, true)
	snapshot("afterBatch")
	call("equipPloy", map[string]any{"tid": 123000, "level": 2}, true)
	call("ploySlotLevelUp", map[string]any{"childType": 1}, true)
	if file := os.Getenv("SHIGUANG_PLOY_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
