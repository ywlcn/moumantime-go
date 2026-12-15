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

func TestSongDevelopmentRoutesOriginalWirePeersAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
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
	nonce := time.Now().UnixNano()
	account := fmt.Sprintf("song-wire-%d", nonce)
	id := nonce%1000000000 + 1000
	_, err = s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.ID = id
		r.Set(gameplay.Key(2004, 5901), 1)
		r.Set(gameplay.Key(2004, 5909), 1)
		return e.Grant(r, gameplay.NewAward(), 154002, 1000000)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: id, Authenticated: true}, &message.Session{Account: account, RoleID: id, Authenticated: true}
	wires := map[string]string{}
	call := func(key, op string, args any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(a, proto.Request{Sequence: 73, Module: "songDynasty", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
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
	call("title", "upgradeTitle", nil, true)
	call("titleTwo", "upgradeTitle", nil, true)
	_, err = s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { return e.UnlockModule(r, 5915) })
	if err != nil {
		t.Fatal(err)
	}
	for _, city := range cfg.Tables["SongCity"] {
		if city.N("area") == 4 {
			call(fmt.Sprintf("investInitial%d", city.N("tid")), "invest", map[string]any{"tid": city.N("tid"), "value": int64(2)}, true)
		}
	}
	call("area", "upgradeArea", map[string]any{"tid": int64(4)}, true)
	call("invest", "invest", map[string]any{"tid": int64(19), "value": int64(3)}, true)
	call("titleThree", "upgradeTitle", nil, true)
	call("unlockArea", "unlockArea", map[string]any{"tid": int64(9)}, true)
	_, err = s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(2164, 20); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for part := int64(1); part <= 4; part++ {
		call(fmt.Sprintf("part%d", part), "upgradeCarPart", map[string]any{"tid": part}, true)
	}
	call("car", "upgradeCar", nil, true)
	_, err = s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(12164, 100); return nil })
	if err != nil {
		t.Fatal(err)
	}
	paid := call("repair", "repairCar", map[string]any{"count": int64(20)}, true)
	if paid.Response.Data != int64(0) {
		t.Fatal("original paid repair consumer expects zero debt number", paid.Response.Data)
	}
	call("badFields", "invest", map[string]any{"tid": int64(19), "value": int64(1), "cost": int64(0)}, false)
	call("badNumber", "upgradeCarPart", map[string]any{"tid": 1.5}, false)
	call("unsupportedCredit", "repairCar", map[string]any{"count": int64(999999)}, false)
	for peerIndex, peer := range []*message.Session{a, b} {
		dt, err := ctx.PollChanges(peer)
		if err != nil || len(dt) == 0 {
			t.Fatal("window did not receive committed song fields", err)
		}
		values := map[int64]int64{}
		for i := 0; i+1 < len(dt); i += 2 {
			key, _ := message.Integer(dt[i])
			value, _ := message.Integer(dt[i+1])
			values[key] = value
		}
		if values[14164] != 2 || values[gameplay.Key(15164, 1)] != 2 || values[12164] != 80 {
			t.Fatal("window retained stale song vehicle", values[14164], values[12164])
		}
		// This fixture is the exact changed array returned to the heartbeat,
		// without manufacturing an unrelated request or response envelope.
		raw, err := msgpack.Marshal(dt)
		if err != nil {
			t.Fatal(err)
		}
		wires[fmt.Sprintf("peer%dChanged", peerIndex)] = base64.StdEncoding.EncodeToString(raw)
	}
	reopen := open()
	defer reopen.Close()
	saved, err := reopen.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(saved, 14164) != 2 || gameplay.Get(saved, gameplay.Key(9164, 19)) != 5 || gameplay.Get(saved, 12164) != 80 {
		t.Fatal("song route state lost after reopen", err)
	}
	if path := os.Getenv("SHIGUANG_SONG_WIRE"); path != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
