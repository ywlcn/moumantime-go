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

func TestTangMarketTasksNativeWireAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1900000000, 0) }}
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
	account := fmt.Sprintf("tang-tasks-wire-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 3150), 1)
		r.Set(gameplay.Key(1135, 901), 1)
		r.Set(gameplay.Key(1135, 902), 1)
		r.Set(gameplay.Key(1023, 103000), 1)
		r.Set(gameplay.Key(2023, 103000), cfg.Get("Mate", 103000).N("init_charm"))
		if err := e.MateDerived(r); err != nil {
			return err
		}
		if err := e.TangMarketRefresh(r); err != nil {
			return err
		}
		_, err := e.TangMarketAppoint(r, []int64{9011}, []int64{103000})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}, &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	wires := map[string]string{}
	save := func(key string, v any) {
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, _ := r.Snapshot()
	save("peerInitialSnapshot", snap)
	call := func(key, op string, data any, want bool) {
		out, err := reg.Dispatch(a, proto.Request{Sequence: 101, Module: "tangMarket", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
		}
		if want {
			save(key, out.Response)
		}
	}
	call("full", "setTaskFull", map[string]any{"tid": int64(1)}, true)
	call("single", "getTaskAward", map[string]any{"tid": int64(1)}, true)
	call("replay", "getTaskAward", map[string]any{"tid": int64(1)}, false)
	call("all", "getAllTaskAward", nil, true)
	call("empty", "getAllTaskAward", nil, false)
	call("early", "getTaskStageAward", map[string]any{"tid": int64(1)}, false)
	_, err = s.Transaction(account, initial, func(r *storage.Role) error { r.Set(14135, 10); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call("stage", "getTaskStageAward", map[string]any{"tid": int64(1)}, true)
	call("stageReplay", "getTaskStageAward", map[string]any{"tid": int64(1)}, false)
	changes, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changes)
	reopened := open()
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 13135) != 1 || gameplay.Get(r, 14135) != 10 || gameplay.Get(r, gameplay.Key(13005, 110245)) != 13000 {
		t.Fatal("task persisted assets mismatch")
	}
	snap, _ = r.Snapshot()
	save("peerRelogSnapshot", snap)
	raw, _ := json.MarshalIndent(wires, "", "  ")
	if err := os.WriteFile("../../../../artifacts/tang-market-tasks-wire.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
}
