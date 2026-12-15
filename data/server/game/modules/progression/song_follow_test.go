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

func TestSongFollowOriginalWireTwoWindowsAndRelogin(t *testing.T) {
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
	account := fmt.Sprintf("song-follow-wire-%d", time.Now().UnixNano())
	role, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5901), 1)
		if err := e.Grant(r, gameplay.NewAward(), 154002, 100000); err != nil {
			return err
		}
		r.Set(21164, 5)
		r.Set(gameplay.Key(1071, 115022), true)
		if err := e.SongRefresh(r); err != nil {
			return err
		}
		_, err := e.SongDevelopment(r, "invest", map[string]any{"tid": int64(19), "value": int64(1)})
		return err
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
	save := func(key string, data any) {
		raw, err := msgpack.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	snapshot, err := role.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("peerInitialSnapshot", snapshot)
	call := func(key, op string, data any, want bool) {
		out, err := reg.Dispatch(a, proto.Request{Sequence: 95, Module: "songDynasty", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
		}
		if want {
			save(key, out.Response)
		}
	}
	call("bad", "setFollowPet", map[string]any{"pos": 101, "pet": 1.5}, false)
	call("assign", "setFollowPet", map[string]any{"pos": int64(101), "pet": int64(115022)}, true)
	call("reassign", "setFollowPet", map[string]any{"pos": int64(201), "pet": int64(115022)}, true)
	call("cancel", "setFollowPet", map[string]any{"pos": int64(201), "pet": int64(0)}, true)
	call("assignAgain", "setFollowPet", map[string]any{"pos": int64(101), "pet": int64(115022)}, true)
	call("move", "moveToCity", map[string]any{"pathList": []any{int64(21)}}, true)
	call("blocked", "setFollowPet", map[string]any{"pos": int64(101), "pet": int64(0)}, false)
	now += 100000
	call("arrive", "arriveCity", nil, true)
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	call("duplicate", "arriveCity", nil, false)
	other := open()
	defer other.Close()
	saved, err := other.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 2164) != 21 || gameplay.Get(saved, gameplay.Key(41071, 115022)) <= 0 || gameplay.Get(saved, gameplay.Key(72164, 115022)) != 101 {
		t.Fatal("follow experience/assignment lost")
	}
	snapshot, err = saved.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("peerRelogSnapshot", snapshot)
	if p := os.Getenv("SHIGUANG_SONG_FOLLOW_WIRE"); p != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
