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

func TestEgyptSoldierOriginalStatsAndRecruitWire(t *testing.T) {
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
		r.Set(1113, 207)
		for _, id := range []int64{32, 36, 39} {
			r.Set(gameplay.Key(9113, id), true)
		}
		r.Set(gameplay.Key(13005, 122006), 1000000)
		r.Set(gameplay.Key(13005, 122004), 1000000)
		return r
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	(&Module{Context: ctx}).registerEgypt(reg)
	s := &message.Session{Account: "egypt-soldier-wire", Authenticated: true}
	events := []any{}
	call := func(op string, data any, valid bool) {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 94, Module: "egypt", Operation: op, Data: data})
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
		r, err := store.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, map[string]any{"operation": op, "request": data, "response": base64.StdEncoding.EncodeToString(b), "attributes": r.Attributes})
	}
	call("soldierUnlock", map[string]any{"tid": int64(501)}, false)
	call("buildUnlock", map[string]any{"tid": int64(809)}, true)
	call("soldierUnlock", map[string]any{"tid": int64(503)}, false)
	call("soldierUnlock", map[string]any{"tid": int64(501)}, true)
	for n := 0; n < 2; n++ {
		call("summonPeople", []any{map[string]any{"build": int64(809), "count": int64(2)}}, true)
		now = now.Add(3 * time.Second)
		call("summonSettle", map[string]any{"tidList": []any{int64(809)}}, true)
		if n == 0 {
			call("soldierUnlock", map[string]any{"tid": int64(502)}, true)
		}
	}
	if output := os.Getenv("SHIGUANG_EGYPT_SOLDIER_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(events, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
