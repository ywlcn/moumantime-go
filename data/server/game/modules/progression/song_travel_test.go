package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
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

func TestSongTravelOriginalWireEnergyRecoveryTwoWindowsAndRelogin(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1900000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer s.Close()
	account := fmt.Sprintf("song-travel-wire-%d", time.Now().UnixNano())
	role, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5901), 1)
		r.Set(gameplay.Key(2004, 5908), 1)
		if err := e.Grant(r, gameplay.NewAward(), 154002, 100000); err != nil {
			return err
		}
		if _, err := e.SongDevelopment(r, "invest", gameconfig.Row{"tid": int64(19), "value": int64(1)}); err != nil {
			return err
		}
		if _, err := e.SongTrade(r, false, []int64{66}, []int64{10}); err != nil {
			return err
		}
		return e.Grant(r, gameplay.NewAward(), 154000, 25200)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}, &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	wires := map[string]string{}
	call := func(key, module, op string, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(a, proto.Request{Sequence: 93, Module: module, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", op, out.Response, err)
		}
		if want {
			raw, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[key] = base64.StdEncoding.EncodeToString(raw)
		}
		return out
	}
	poll := func(key string) {
		t.Helper()
		changed, err := ctx.PollChanges(b)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := msgpack.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	initial, err := role.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	initialRaw, err := msgpack.Marshal(initial)
	if err != nil {
		t.Fatal(err)
	}
	// Login bootstrap uses this exact persisted Role.Snapshot representation.
	wires["peerInitialSnapshot"] = base64.StdEncoding.EncodeToString(initialRaw)
	call("badStart", "songDynasty", "moveToCity", map[string]any{"pathList": []any{int64(19), int64(21)}}, false)
	call("move", "songDynasty", "moveToCity", map[string]any{"pathList": []any{int64(21)}}, true)
	poll("peerMoveChanged")
	call("early", "songDynasty", "arriveCity", nil, false)
	call("badSpeed", "songDynasty", "speedUp", map[string]any{"count": 1.5}, false)
	call("speed", "songDynasty", "speedUp", map[string]any{"count": int64(25200)}, true)
	poll("peerSpeedChanged")
	// Reopening a store and creating a fresh Session proves the persisted
	// destination/deadline can be consumed by a reconnect, not only one socket.
	other := open()
	defer other.Close()
	otherCtx := &message.Context{Store: other, Engine: e, Initialize: user.Initial}
	// A restart recreates the Context's process-owned notification sequence.
	// Reconnect both windows; cross-Store transaction contention is tested in
	// gameplay, without claiming cross-process notification delivery here.
	ctx = otherCtx
	b = &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	otherReg := message.NewRegistry()
	(&Module{Context: otherCtx}).RegisterHandlers(otherReg)
	a = &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	reg = otherReg
	call("arrive", "songDynasty", "arriveCity", nil, true)
	poll("peerArriveChanged")
	call("replay", "songDynasty", "arriveCity", nil, false)
	now += 600
	call("recover", "item", "recoverItem", map[string]any{"tid": int64(154000)}, true)
	saved, err := other.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(saved, 2164) != 21 || gameplay.Get(saved, gameplay.Key(13005, 154000)) != 1800 || gameplay.Get(saved, 12164) != 150 || gameplay.Get(saved, 1164) != 25200 || gameplay.Get(saved, gameplay.Key(8164, 21)) != 1 {
		t.Fatal("relogged journey, energy or clock mismatch", err)
	}
	if path := os.Getenv("SHIGUANG_SONG_TRAVEL_WIRE"); path != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
