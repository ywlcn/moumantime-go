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

func TestSongTasksOriginalWireTwoWindowsAndRelogin(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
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
	account := fmt.Sprintf("song-task-wire-%d", time.Now().UnixNano())
	role, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5901), 1)
		if err := e.Grant(r, gameplay.NewAward(), 154037, 30); err != nil {
			return err
		}
		return e.SongRefresh(r)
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
		out, err := reg.Dispatch(a, proto.Request{Sequence: 94, Module: "songDynasty", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
		}
		if want {
			save(key, out.Response)
		}
	}
	call("bad", "finishTask", map[string]any{"tid": 1}, false)
	call("full", "setTaskFull", nil, true)
	call("finish", "finishTask", nil, true)
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	call("duplicate", "finishTask", nil, false)
	other := open()
	defer other.Close()
	saved, err := other.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 27164) != 2 || gameplay.Get(saved, gameplay.Key(13005, 154001)) != 5 {
		t.Fatal("task reward/progress lost")
	}
	snapshot, err = saved.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("peerRelogSnapshot", snapshot)
	if p := os.Getenv("SHIGUANG_SONG_TASKS_WIRE"); p != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
