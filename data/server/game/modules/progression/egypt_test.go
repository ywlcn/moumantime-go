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

func TestEgyptOriginalWireRoutesAndPeerAttributes(t *testing.T) {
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
	// This adapter fixture has resources and pre-existing cumulative population;
	// TestEgyptNewPlayerRealProgressionProductionAndAge separately proves zero-stock progression.
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(gameplay.Key(2004, 2040), 1)
		r.Set(gameplay.Key(38113, 801), 20)
		r.Set(33113, 80)
		for _, id := range []int64{122001, 122002, 122003, 122004, 122005, 122006, 122007, 110207, 110212} {
			r.Set(gameplay.Key(13005, id), 100000)
		}
		return r
	}
	r, err := store.Transaction("egypt-wire", func() *storage.Role { return initial("egypt-wire") }, func(r *storage.Role) error { return e.EgyptSync(r) })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	(&Module{Context: ctx}).registerEgypt(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: r.Account, Authenticated: true}
	peer := &message.Session{Account: r.Account, Authenticated: true}
	events := []any{}
	ops := map[string]bool{}
	call := func(op string, input any, valid bool) {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 73, Module: "egypt", Operation: op, Data: input})
		if err != nil {
			t.Fatal(err)
		}
		if (out.Response.Code == nil) != valid {
			t.Fatal(op, out.Response)
		}
		if !valid {
			return
		}
		ops[op] = true
		b, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		role, err := store.LoadOrCreate(r.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		changed, err := ctx.PollChanges(peer)
		if err != nil {
			t.Fatal(err)
		}
		pong, err := msgpack.Marshal(map[string]any{"t": now.UnixMilli(), "changed": changed})
		if err != nil {
			t.Fatal(err)
		}
		pushes := ctx.Drain(peer)
		peerFrames := []string{base64.StdEncoding.EncodeToString(pong)}
		for _, push := range pushes {
			wire, err := msgpack.Marshal(push)
			if err != nil {
				t.Fatal(err)
			}
			peerFrames = append(peerFrames, base64.StdEncoding.EncodeToString(wire))
		}
		events = append(events, map[string]any{"operation": op, "request": input, "response": base64.StdEncoding.EncodeToString(b), "peerFrames": peerFrames, "attributes": role.Attributes})
	}
	call("buildUnlock", map[string]any{"tid": 801.5}, false)
	call("collect", map[string]any{"count": int64(999)}, false)
	call("setTaskFull", nil, false)
	call("finishTask", nil, false)
	for n := 0; n < 5; n++ {
		call("collect", nil, true)
	}
	call("setTaskFull", nil, true)
	call("finishTask", nil, true)
	call("buildUnlock", map[string]any{"tid": int64(801)}, true)
	call("finishTask", nil, true)
	call("summonPeople", []any{map[string]any{"build": int64(801), "count": int64(2)}}, true)
	call("summonSettle", map[string]any{"tidList": []any{int64(801)}}, true)
	now = now.Add(3 * time.Second)
	call("summonSettle", map[string]any{"tidList": []any{int64(801), int64(801)}}, true)
	call("summonOffline", nil, true)
	call("finishTask", nil, true)
	call("techUnlock", map[string]any{"tid": int64(1)}, true)
	call("techUnlock", map[string]any{"tid": int64(2)}, true)
	call("pray", map[string]any{"count": int64(1), "fromAssistant": false}, true)
	call("buildUnlock", map[string]any{"tid": int64(802)}, true)
	call("childBuildLevelUp", map[string]any{"tid": int64(802)}, true)
	call("addWorker", map[string]any{"tid": int64(802), "count": int64(5)}, true)
	call("childBuildAllLevelUp", map[string]any{"tid": int64(802)}, true)
	call("addWorker", map[string]any{"tid": int64(802), "count": int64(10)}, true)
	call("buildLevelUp", map[string]any{"tid": int64(802)}, true)
	call("buildUnlock", map[string]any{"tid": int64(803)}, true)
	call("godUnlock", map[string]any{"tid": int64(3)}, true)
	call("godLevelUp", map[string]any{"tid": int64(3)}, true)
	call("gainStepAward", map[string]any{"tidList": []any{int64(1), int64(2)}}, true)
	call("stepUp", nil, true)
	if len(ops) != 17 {
		t.Fatal("missing Egypt operation fixture", len(ops))
	}
	if output := os.Getenv("SHIGUANG_EGYPT_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(map[string]any{"initial": r.Attributes, "events": events}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
