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

func TestEgyptMissionOriginalConsumersWireAndGeometry(t *testing.T) {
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
		for _, pair := range [][3]int64{{809, 501, 300}, {810, 601, 20}, {811, 701, 80}} {
			r.Set(gameplay.Key(20113, pair[0]), 1)
			r.Set(gameplay.Key(24113, pair[1]/100), pair[1])
			r.Set(gameplay.Key(38113, pair[0]), pair[2])
		}
		return r
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	(&Module{Context: ctx}).registerEgypt(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: "egypt-mission-wire", Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	events := []any{}
	call := func(op string, data any, valid bool) {
		t.Helper()
		before, err := store.LoadOrCreate(s.Account, func() *storage.Role { return initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		out, err := reg.Dispatch(s, proto.Request{Sequence: 97, Module: "egypt", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != valid {
			t.Fatal(op, err, out.Response)
		}
		if !valid {
			return
		}
		after, err := store.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := msgpack.Marshal(out.Response)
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
		var fight any
		if data := after.Data["egypt:mission:fight"]; len(data) > 0 {
			if err = json.Unmarshal(data, &fight); err != nil {
				t.Fatal(err)
			}
		}
		events = append(events, map[string]any{"operation": op, "request": data, "at": now.Unix(), "before": before.Attributes, "response": base64.StdEncoding.EncodeToString(wire), "peer": base64.StdEncoding.EncodeToString(pong), "attributes": after.Attributes, "fight": fight})
	}
	call("setMoveTargetTile", map[string]any{"tile": int64(286), "nearTile": int64(1)}, false)
	call("switchMissionChapter", map[string]any{"tid": int64(2)}, false)
	for _, pair := range [][2]int64{{2, 1}, {3, 2}, {4, 3}, {5, 4}} {
		call("setMoveTargetTile", map[string]any{"tile": pair[0], "nearTile": pair[1]}, true)
		call("teamArriveTile", nil, false)
		now = now.Add(2 * time.Second)
		call("teamArriveTile", nil, true)
		if pair[0] != 4 {
			call("fightFinish", nil, false)
			now = now.Add(4 * time.Second)
			call("fightFinish", nil, true)
		}
	}
	call("getTotalTileAward", nil, true)
	call("getMissionAchieveAward", map[string]any{"tid": int64(1)}, true)
	// Exercise successful chapter switching with an authoritative pre-existing
	// completed-chapter flag. Region-one combat above does not claim all chapter one.
	if _, err = store.Transaction(s.Account, nil, func(r *storage.Role) error { r.Set(gameplay.Key(15120, 1), true); return nil }); err != nil {
		t.Fatal(err)
	}
	call("switchMissionChapter", map[string]any{"tid": int64(2)}, true)
	matrix := []any{}
	for _, left := range cfg.Tables["EgyptMissionTile"] {
		a := left.N("tid")
		if a > 285 {
			break
		}
		for _, b := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 20, 30, 100, 200, 285, 286, 571} {
			matrix = append(matrix, map[string]any{"a": a, "b": b, "connected": e.EgyptTilesConnected(a, b), "near": e.EgyptMissionNear(a, b)})
		}
	}
	if output := os.Getenv("SHIGUANG_EGYPT_MISSION_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(map[string]any{"events": events, "matrix": matrix}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
