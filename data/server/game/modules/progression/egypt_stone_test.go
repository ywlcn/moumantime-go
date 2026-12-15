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

func TestEgyptStoneOriginalHarvestWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(gameplay.Key(2004, 2040), 1)
		r.Set(1113, 203)
		r.Set(gameplay.Key(20113, 801), 13)
		r.Set(gameplay.Key(9113, 4), true)
		r.Set(gameplay.Key(13005, 122001), 100000)
		r.Set(gameplay.Key(13005, 122003), 100000)
		return r
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	(&Module{Context: ctx}).registerEgypt(reg)
	s := &message.Session{Account: "egypt-stone-wire", Authenticated: true}
	events := []any{}
	call := func(op string, data any, valid bool) {
		t.Helper()
		before, err := store.LoadOrCreate(s.Account, func() *storage.Role { return initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		out, err := reg.Dispatch(s, proto.Request{Sequence: 92, Module: "egypt", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != valid {
			t.Fatal(op, err, out.Response)
		}
		if !valid {
			return
		}
		b, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		after, err := store.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, map[string]any{"operation": op, "at": now.Unix(), "before": before.Attributes, "response": base64.StdEncoding.EncodeToString(b), "after": after.Attributes})
	}
	call("stoneUnlock", map[string]any{"tid": 1.5}, false)
	call("stoneUnlock", map[string]any{"tid": int64(2)}, false)
	call("stoneUnlock", map[string]any{"tid": int64(1)}, true)
	call("stoneSettle", nil, true)
	call("stoneSettle", nil, false)
	now = now.Add(10 * time.Minute)
	call("stoneSettle", nil, true)
	now = now.Add(30 * time.Second)
	call("stoneLvUp", map[string]any{"tid": int64(1)}, true)
	now = now.Add(5 * 24 * time.Hour)
	call("stoneSettle", nil, true)
	if output := os.Getenv("SHIGUANG_EGYPT_STONE_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(events, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
