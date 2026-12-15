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
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

func TestTreasureRoutesClientWireAndRefusals(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(3061, time.Now().Unix()-365*86400)
		for _, id := range []int64{5103, 5106, 5107, 5108} {
			r.Set(gameplay.Key(2004, id), 1)
		}
		return r
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerTreasureEquipment(reg)
	account := "treasure-wire-test"
	r, err := s.LoadOrCreate(account, func() *storage.Role { return initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	mutate := func(fn func(*storage.Role) error) {
		t.Helper()
		_, err := s.Transaction(account, func() *storage.Role { return initial(account) }, fn)
		if err != nil {
			t.Fatal(err)
		}
	}
	mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(1022, 102002), 1)
		r.Set(gameplay.Key(13005, 110251), 50)
		r.Set(gameplay.Key(13005, 110221), 1)
		r.Set(gameplay.Key(13005, 110250), 100)
		r.Set(gameplay.Key(13005, 101000), 500)
		if err := e.GrantTreasure(r, gameplay.NewAward(), 136001, 6); err != nil {
			return err
		}
		return e.GrantTreasure(r, gameplay.NewAward(), 136021, 1)
	})
	wires := map[string]string{}
	initialRole, err := s.LoadOrCreate(account, func() *storage.Role { return initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	initialItems, err := e.TreasureSnapshot(initialRole)
	if err != nil {
		t.Fatal(err)
	}
	initialWire, err := msgpack.Marshal(proto.Response{Sequence: 31, Data: initialItems})
	if err != nil {
		t.Fatal(err)
	}
	call := func(op string, data any, want bool) message.Result {
		t.Helper()
		res, err := reg.Dispatch(session, proto.Request{Sequence: 31, Module: "treasure", Operation: op, Data: data})
		if err != nil || (res.Response.Code == nil) != want {
			t.Fatalf("%s want=%v result=%+v err=%v", op, want, res, err)
		}
		if want {
			wire, err := msgpack.Marshal(res.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(wire)
		}
		return res
	}
	for _, test := range []struct {
		op   string
		data any
	}{{"wear", map[string]any{"id": 1, "giantId": 102001}}, {"forge", map[string]any{"id": 110251, "count": 1.5, "isAutoDiscompose": false}}, {"refine", map[string]any{"id": 1, "slotId": 8}}, {"takeOff", map[string]any{"id": 1}}, {"starUp", map[string]any{"id": 1, "useIdKeyList": []any{1, 2, 3, 4}, "useStoneCount": 0}}, {"discompose", map[string]any{"ids": []any{2, 2}}}} {
		call(test.op, test.data, false)
	}
	call("wear", []any{map[string]any{"id": 1, "giantId": 102001}, map[string]any{"id": 6, "giantId": 102002}}, true)
	call("refine", map[string]any{"id": 1, "slotId": 1}, true)
	call("refineConfirm", map[string]any{"id": 1, "slotId": 1}, true)
	call("starUp", map[string]any{"id": 1, "useIdKeyList": []any{2, 3, 4, 5}, "useStoneCount": 0}, true)
	call("inherit", map[string]any{"curId": 1, "selectId": 6}, true)
	call("takeOff", map[string]any{"id": 102001}, true)
	call("discompose", map[string]any{"ids": []any{1}}, true)
	call("smelt", map[string]any{"ids": []any{7}}, true)
	call("forge", map[string]any{"id": 110251, "count": 1, "isAutoDiscompose": false}, true)
	call("grub", map[string]any{"count": 1, "isAd": 0, "isAutoDiscompose": false}, true)
	mutate(func(r *storage.Role) error {
		for _, raw := range cfg.Get("TreasureCombine", 101).A("treasures") {
			r.Set(gameplay.Key(15143, gameconfig.Number(raw)), 1)
		}
		return nil
	})
	call("upgradeCombine", map[string]any{"tid": 101}, true)
	if len(wires) != 11 {
		t.Fatal("missing successful routes", len(wires))
	}
	wires["initial"] = base64.StdEncoding.EncodeToString(initialWire)
	if file := os.Getenv("SHIGUANG_TREASURE_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
