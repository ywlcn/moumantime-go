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

func TestRuneOriginalWireRoutesAndShapeMatrix(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC) }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 100)
		r.Set(gameplay.Key(2004, 2047), 1)
		r.Set(gameplay.Key(2004, 2050), 1)
		r.Set(3098, 99)
		r.Set(4098, 99)
		for _, id := range []int64{110208, 110209, 101000} {
			r.Set(gameplay.Key(13005, id), 10000)
		}
		return r
	}
	r, err := store.Transaction("rune-wire", func() *storage.Role { return initial("rune-wire") }, func(r *storage.Role) error {
		for _, pair := range [][2]int64{{122101, 12}, {122110, 10}, {122103, 3}} {
			if err := e.GrantRuneStone(r, gameplay.NewAward(), pair[0], pair[1]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := e.RuneSnapshot(r)
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	(&Module{Context: ctx}).registerRunes(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	peer := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	type event struct {
		Operation  string            `json:"operation"`
		Data       any               `json:"data"`
		Response   string            `json:"response"`
		Snapshot   gameplay.RuneData `json:"snapshot"`
		OwnPushes  []proto.Push      `json:"ownPushes"`
		PeerPushes []proto.Push      `json:"peerPushes"`
		OwnFrames  []string          `json:"ownFrames"`
		PeerFrames []string          `json:"peerFrames"`
	}
	events := []event{}
	call := func(op string, input any, ok bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 47, Module: "rune", Operation: op, Data: input})
		if err != nil {
			t.Fatal(err)
		}
		if (out.Response.Code == nil) != ok {
			t.Fatalf("%s %+v", op, out.Response)
		}
		if ok {
			wire, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			role, err := store.LoadOrCreate(r.Account, nil)
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := e.RuneSnapshot(role)
			if err != nil {
				t.Fatal(err)
			}
			peers := ctx.Drain(peer)
			pack := func(value any) string {
				t.Helper()
				b, err := msgpack.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				return base64.StdEncoding.EncodeToString(b)
			}
			ownFrames := []string{base64.StdEncoding.EncodeToString(wire)}
			peerFrames := []string{}
			for _, push := range out.Pushes {
				ownFrames = append(ownFrames, pack(push))
			}
			for _, push := range peers {
				peerFrames = append(peerFrames, pack(push))
			}
			events = append(events, event{op, input, base64.StdEncoding.EncodeToString(wire), snapshot, out.Pushes, peers, ownFrames, peerFrames})
			n := 0
			for _, push := range out.Pushes {
				if push.OpCode == 20470001 {
					n++
				}
			}
			if n != 0 {
				t.Fatal("sender full snapshot would race the original request callback")
			}
			n = 0
			for _, push := range peers {
				if push.OpCode == 20470001 {
					n++
				}
			}
			if n != 1 {
				t.Fatal("peer window did not receive exactly one rune snapshot", n)
			}
			for _, push := range ctx.Drain(session) {
				if push.OpCode == 20470001 {
					t.Fatal("sender received its own queued rune snapshot")
				}
			}
		}
		return out
	}
	call("inlayStone", map[string]any{"stoneId": int64(1), "boxTid": int64(1), "targetTiledId": 14.5}, false)
	call("unlockBox", map[string]any{"boxTid": int64(1)}, true)
	call("unlockTiled", map[string]any{"boxTid": int64(1), "tiledId": int64(5)}, true)
	call("unlockTiled", map[string]any{"boxTid": int64(1), "tiledId": int64(23)}, true)
	call("unlockTiled", map[string]any{"boxTid": int64(1), "tiledId": int64(27)}, true)
	call("unlockBox", map[string]any{"boxTid": int64(2)}, true)
	call("changeTotem", map[string]any{"boxTid": int64(2), "totemTid": int64(1)}, true)
	call("inlayStone", map[string]any{"stoneId": int64(1), "boxTid": int64(1), "targetTiledId": int64(14)}, true)
	call("lockStone", map[string]any{"stoneId": int64(1), "lock": true}, true)
	call("unloadStone", map[string]any{"stoneId": int64(1)}, true)
	call("compoundStone", map[string]any{"stoneIdList": []any{int64(1), int64(2), int64(3)}}, false)
	call("lockStone", map[string]any{"stoneId": int64(1), "lock": false}, true)
	call("compoundStone", map[string]any{"stoneIdList": []any{int64(1), int64(2), int64(3)}}, true)
	call("oneKeyCompound", map[string]any{"propCnt": int64(1), "count": int64(2), "isFailContinue": false, "banSameColor": false}, true)
	call("refreshStone", map[string]any{"stoneId": int64(23)}, true)
	call("replaceStoneProp", map[string]any{"stoneId": int64(23)}, true)
	call("fuseStone", map[string]any{"stoneIdList": []any{int64(13), int64(14)}}, true)
	// A's queued snapshot must not roll B back after B commits a new mutation.
	roleBefore, err := store.LoadOrCreate(session.Account, func() *storage.Role { return initial(session.Account) })
	if err != nil {
		t.Fatal(err)
	}
	interleavedInitial, err := e.RuneSnapshot(roleBefore)
	if err != nil {
		t.Fatal(err)
	}
	interleavedSteps := []any{}
	for _, step := range []struct {
		sender *message.Session
		id     int64
	}{{session, 10}, {peer, 11}} {
		out, err := reg.Dispatch(step.sender, proto.Request{Sequence: 48, Module: "rune", Operation: "lockStone", Data: map[string]any{"stoneId": step.id, "lock": true}})
		if err != nil || out.Response.Code != nil {
			t.Fatal("interleaved mutation", err, out.Response)
		}
		frame, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		interleavedSteps = append(interleavedSteps, map[string]any{"stoneId": step.id, "response": base64.StdEncoding.EncodeToString(frame)})
	}
	peerB := ctx.Drain(peer)
	snapshotCount := 0
	for _, push := range peerB {
		if push.OpCode != 20470001 {
			continue
		}
		snapshotCount++
		current, ok := push.Data.(gameplay.RuneData)
		if !ok {
			t.Fatal("unexpected rune snapshot type")
		}
		locks := map[int64]bool{}
		for _, stone := range current.Stones {
			locks[stone.ID] = stone.Lock
		}
		if !locks[10] || !locks[11] {
			t.Fatal("queued peer snapshot rolled a newer committed mutation back")
		}
	}
	if snapshotCount != 1 {
		t.Fatal("interleaved drain must deliver exactly one latest rune snapshot", snapshotCount)
	}
	packFrames := func(pushes []proto.Push) []string {
		frames := []string{}
		for _, push := range pushes {
			frame, err := msgpack.Marshal(push)
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, base64.StdEncoding.EncodeToString(frame))
		}
		return frames
	}
	interleaved := map[string]any{"initial": interleavedInitial, "steps": interleavedSteps, "peerAFrames": packFrames(ctx.Drain(session)), "peerBFrames": packFrames(peerB)}
	matrix := []any{}
	geometry := gameplay.RuneData{Boxes: []gameplay.RuneBoxInfo{{Tid: 1, Unlocks: []int64{}}}, Stones: []gameplay.RuneStoneInfo{}}
	for _, row := range cfg.Tables["RuneStone"] {
		for target := int64(0); target < 60; target++ {
			s := gameplay.RuneStoneInfo{ID: 1, Tid: row.N("tid")}
			matrix = append(matrix, map[string]any{"tid": s.Tid, "target": target, "allowed": e.RuneInlayAllowed(geometry, s, 1, target)})
		}
	}
	if output := os.Getenv("SHIGUANG_RUNE_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(map[string]any{"initial": data, "events": events, "geometry": geometry, "matrix": matrix, "interleaved": interleaved}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
