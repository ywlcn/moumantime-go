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
	"sync"
	"testing"
	"time"
)

func TestJoyLifePracticeRegisteredWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	acc := fmt.Sprintf("joy-life-wire-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(acc) }
	actor, err := a.Transaction(acc, init, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5150), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		reg := message.NewRegistry()
		m.registerJoyLifePractice(reg)
		return reg
	}
	ra, rb := mk(a), mk(b)
	call := func(reg *message.Registry, op string, args any, role int64) message.Result {
		out, er := reg.Dispatch(&message.Session{Account: acc, RoleID: role, Authenticated: true}, proto.Request{Sequence: 31, Module: "joyLife", Operation: op, Data: args})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	args := map[string]any{"activityId": int64(814)}
	for _, bad := range []any{nil, map[string]any{"activityId": 814.5}, map[string]any{"activityId": int64(813)}, map[string]any{"activityId": int64(814), "extra": true}} {
		if call(ra, "startMeditate", bad, actor.ID).Response.Code == nil {
			t.Fatal("invalid schema accepted", bad)
		}
	}
	if call(ra, "startMeditate", args, actor.ID+1).Response.Code == nil {
		t.Fatal("foreign role accepted")
	}
	if call(ra, "leaveSecondMenu", args, actor.ID).Response.Code == nil {
		t.Fatal("unopened menu accepted")
	}
	wires := map[string]string{}
	good := func(key, op string, reg *message.Registry) proto.Response {
		out := call(reg, op, args, actor.ID).Response
		if out.Code != nil {
			t.Fatal(op, out)
		}
		raw, er := msgpack.Marshal(out)
		if er != nil {
			t.Fatal(er)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
		return out
	}
	good("initial", "getUserDataForEnterActivity", ra)
	good("enter", "enterSecondMenu", ra)
	good("start", "startMeditate", ra)
	now = now.Add(60 * time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out := call(reg, "getChangeData", args, actor.ID).Response
			if out.Code != nil {
				t.Error(out)
				return
			}
			if out.Data.(map[string]any)["changeData"].(map[string]any)["practiceVal"] != int64(100) {
				t.Error("duplicate elapsed reward", out)
			}
		}(i)
	}
	wg.Wait()
	good("change", "getChangeData", rb)
	good("leave", "leaveSecondMenu", ra)
	c := open()
	defer c.Close()
	rc := mk(c)
	reopened := good("reopen", "getUserDataForEnterActivity", rc)
	if reopened.Data.(map[string]any)["userData"].(map[string]any)["practiceVal"] != int64(100) {
		t.Fatal("reopen lost practice")
	}
	if call(rc, "leaveSecondMenu", args, actor.ID).Response.Code == nil {
		t.Fatal("reopen lost closed menu")
	}
	if p := os.Getenv("SHIGUANG_JOY_LIFE_PRACTICE_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
