package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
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

func TestSongAutoRunOriginalWireTwoWindowsAndRelogin(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1900000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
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
	account := fmt.Sprintf("song-auto-wire-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	role, err := s.Transaction(account, initial, func(r *storage.Role) error {
		for _, mod := range []int64{5901, 5908, 5913} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		r.Set(gameplay.Key(2096, 5), 1)
		r.Set(13161, 1)
		r.Set(19164, e.Sec()-9*86400)
		if err := e.Grant(r, gameplay.NewAward(), 154002, 100000); err != nil {
			return err
		}
		if err := e.Grant(r, gameplay.NewAward(), 154000, 4000); err != nil {
			return err
		}
		return e.SongAutoConfig(r, "setAutoBuyCityAndGoods", 1, nil, []gameplay.SongAutoCity{{City: 19, Goods: []int64{66}, Counts: []int64{10}}, {City: 21, Goods: []int64{75}, Counts: []int64{10}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}, &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	wires := map[string]string{}
	save := func(key string, data any) {
		raw, err := msgpack.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, _ := role.Snapshot()
	save("peerInitialSnapshot", snap)
	call := func(key, op string, data any, want bool) {
		out, err := reg.Dispatch(a, proto.Request{Sequence: 99, Module: "songDynasty", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
		}
		if want {
			save(key, out.Response)
		}
	}
	path := []any{int64(19), int64(21), int64(19)}
	call("bad", "setAutoRunning", map[string]any{"line": 1, "autoMode": 0}, false)
	call("start", "setAutoRunning", map[string]any{"line": 1, "autoMode": false}, true)
	call("depart", "autoTick", map[string]any{"pathList": path}, true)
	role, err = s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	now = gameplay.Get(role, 3164) + gameplay.Get(role, 4164)
	call("arrive", "autoTick", map[string]any{"pathList": path}, true)
	call("stop", "stopAutoRunning", nil, true)
	_, err = s.Transaction(account, initial, func(r *storage.Role) error {
		// Independent fixture for the reserve boundary after natural recovery.
		r.Set(gameplay.Key(13005, 154000), 4000)
		r.State["song:energy:anchor"] = now
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call("assistant", "assistantAutoRun", map[string]any{"line": 1, "autoMode": false, "pathList": path}, true)
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	reopened := open()
	defer reopened.Close()
	saved, err := reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 54164) != 0 || gameplay.Get(saved, 63164) != 6 || gameplay.Get(saved, 58164) <= 0 || gameplay.Get(saved, gameplay.Key(13005, 154000)) != 3600 {
		t.Fatal("report or reserve lost", gameplay.Get(saved, 54164), gameplay.Get(saved, 63164), gameplay.Get(saved, 58164), gameplay.Get(saved, gameplay.Key(13005, 154000)))
	}
	snap, _ = saved.Snapshot()
	save("peerRelogSnapshot", snap)
	call("seen", "seeAutoResult", nil, true)
	if p := os.Getenv("SHIGUANG_SONG_AUTO_RUN_WIRE"); p != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
