package progression

import (
	"encoding/base64"
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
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

func TestEgyptMissionAutoOriginalConsumersAndTwoWindows(t *testing.T) {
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
		r.Set(gameplay.Key(2004, 2048), 1)
		r.Set(1113, 207)
		for _, p := range [][3]int64{{809, 501, 300}, {810, 601, 20}, {811, 701, 80}} {
			r.Set(gameplay.Key(20113, p[0]), 1)
			r.Set(gameplay.Key(24113, p[1]/100), p[1])
			r.Set(gameplay.Key(38113, p[0]), p[2])
		}
		return r
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerEgypt(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: "egypt-auto-wire", Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	events := []any{}
	call := func(op string, data any, valid bool) {
		t.Helper()
		before, err := store.LoadOrCreate(s.Account, func() *storage.Role { return initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		result, err := reg.Dispatch(s, proto.Request{Sequence: 98, Module: "egypt", Operation: op, Data: data})
		if err != nil || (result.Response.Code == nil) != valid {
			t.Fatal(op, err, result.Response)
		}
		if !valid {
			return
		}
		after, err := store.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := msgpack.Marshal(result.Response)
		if err != nil {
			t.Fatal(err)
		}
		changed, err := ctx.PollChanges(peer)
		if err != nil {
			t.Fatal(err)
		}
		pong, err := msgpack.Marshal(map[string]any{"changed": changed, "t": now.UnixMilli()})
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, map[string]any{"operation": op, "request": data, "at": now.Unix(), "before": before.Attributes, "attributes": after.Attributes, "response": base64.StdEncoding.EncodeToString(response), "peer": base64.StdEncoding.EncodeToString(pong)})
	}
	call("autoFight", true, false)
	for _, bad := range []any{1, "true", map[string]any{"open": true}, nil} {
		call("autoFight", bad, false)
	}
	call("tryUseAutoFight", nil, true)
	call("autoFight", true, true)
	call("setMoveTargetTile", map[string]any{"tile": int64(2), "nearTile": int64(1)}, true)
	now = now.Add(2 * time.Second)
	call("teamArriveTile", nil, true)
	call("autoFight", false, true)
	now = now.Add(4 * time.Second)
	call("fightFinish", nil, true)
	call("getTotalTileAward", nil, true)
	call("clearAutoRecord", nil, true)
	if output := os.Getenv("SHIGUANG_EGYPT_AUTO_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(events, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
