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

func TestHelperOpinionHandlersAndOriginalWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 10)
		r.Set(gameplay.Key(3020, 301), 1)
		r.Set(gameplay.Key(2020, 301), 1)
		r.Set(gameplay.Key(2004, 102), 1)
		r.Set(gameplay.Key(2004, 5009), 1)
		return r
	}
	r, err := s.LoadOrCreate("helper-wire", func() *storage.Role { return initial("helper-wire") })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Engine: e, Store: s, Initialize: initial}}).registerHelperOpinion(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	wires := map[string]string{}
	encode := func(key string, response proto.Response) {
		t.Helper()
		b, err := msgpack.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(b)
	}
	snapshot, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	encode("initial", proto.Response{Sequence: 41, Data: snapshot})
	call := func(module, op string, data any, ok bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 41, Module: module, Operation: op, Data: data})
		if err != nil {
			t.Fatal(err)
		}
		if (out.Response.Code == nil) != ok {
			t.Fatalf("%s.%s unexpected response %+v", module, op, out.Response)
		}
		if ok {
			encode(op, out.Response)
		}
		return out
	}
	call("helper", "start", map[string]any{"open": int64(1)}, false)
	call("helper", "collect", map[string]any{"count": int64(99)}, false)
	call("helper", "start", map[string]any{"open": true}, true)
	now = now.Add(30 * time.Second)
	call("helper", "collect", nil, true)
	out := call("helper", "gainAward", nil, true)
	if len(out.Response.Data.(*gameplay.Award).IDs) == 0 {
		t.Fatal("claim missing reward")
	}
	call("helper", "watchAd", nil, true)
	_, err = s.Transaction(r.Account, nil, func(r *storage.Role) error { r.Set(gameplay.Key(2020, 301), 10); return e.HelperOpinionSync(r) })
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	call("opinion", "gainSatisfactionAward", map[string]any{"tid": int64(2)}, false)
	out = call("opinion", "gainSatisfactionAward", map[string]any{"tid": int64(1)}, true)
	if len(out.Response.Data.(*gameplay.Award).IDs) != 4 {
		t.Fatal("yesterday tier reward")
	}
	final, err := s.LoadOrCreate(r.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	finalSnapshot, err := final.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	encode("final", proto.Response{Sequence: 41, Data: finalSnapshot})
	if output := os.Getenv("SHIGUANG_HELPER_OPINION_WIRE_OUTPUT"); output != "" {
		data, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
