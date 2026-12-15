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

func TestPloyNormalProgressionRoutesAndWire(t *testing.T) {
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
	(&Module{Context: ctx}).registerPloyNormalProgression(reg)
	account := "ploy-normal-wire"
	mutate := func(fn func(*storage.Role) error) *storage.Role {
		t.Helper()
		r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, fn)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	actor := mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5005), 1)
		r.Set(4122, 99)
		r.Set(gameplay.Key(13005, 110134), 1)
		if err := e.GrantPloy(r, gameplay.NewAward(), 123000, 64); err != nil {
			return err
		}
		for i := 0; i < 5; i++ {
			if err := e.PloyCombine(r, 0, 0, true); err != nil {
				return err
			}
		}
		return nil
	})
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
		b, err := msgpack.Marshal(proto.Response{Sequence: 43, Data: items})
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(b)
	}
	call := func(op string, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 43, Module: "ploy", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out, err)
		}
		if want {
			if op == "ployDraw" || op == "ployDeduce" {
				for _, p := range out.Pushes {
					if p.OpCode == 50050001 {
						t.Fatal("source inventory push before client mutation")
					}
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
	snapshot("beforeDeduce")
	call("ployDeduce", map[string]any{"tid": 123000}, true)
	snapshot("afterDeduce")
	call("migrateDeduce", nil, true)
	snapshot("beforeDraw")
	call("ployDraw", map[string]any{"count": 1, "isAdCnt": false}, true)
	snapshot("afterDraw")
	mutate(func(r *storage.Role) error {
		for _, raw := range cfg.Get("PloyIllustrate", 1).A("combine") {
			if err := e.GrantPloy(r, gameplay.NewAward(), gameconfig.Number(raw), 1); err != nil {
				return err
			}
		}
		for _, slot := range cfg.Tables["PloySmallType"] {
			for _, row := range cfg.Tables["Ploy"] {
				if row.N("childType") == slot.N("tid") && cfg.Get("Item", row.N("tid")).N("quality") < 6 {
					if err := e.GrantPloy(r, gameplay.NewAward(), row.N("tid"), 1); err != nil {
						return err
					}
					if err := e.PloyEquip(r, row.N("tid"), 1); err != nil {
						return err
					}
					break
				}
			}
		}
		return nil
	})
	call("ployIllustrateLevelUp", map[string]any{"tid": 1, "targetLevel": 1}, true)
	call("ployIllustrateLevelUp", map[string]any{"tid": 1, "targetLevel": 1}, false)
	call("ployResonance", nil, true)
	if file := os.Getenv("SHIGUANG_PLOY_PROGRESS_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
