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

func TestBuildRemainingHandlersRefusalVisitAndCost(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC) }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 10)
		r.Set(gameplay.Key(3020, 301), 1)
		r.Set(gameplay.Key(2020, 301), 1)
		r.Set(gameplay.Key(13005, 110005), 10000)
		r.Set(gameplay.Key(13005, 100001), 10000)
		r.Set(gameplay.Key(13005, 100003), 10000)
		if account == "build-visit-owner" {
			r.Set(gameplay.Key(3020, 401), 1)
			r.Set(gameplay.Key(2020, 401), 1)
			r.Set(gameplay.Key(4020, 401), 10)
			r.Set(gameplay.Key(27020, e.Factory(401).N("tid")), 5)
		}
		return r
	}
	r, err := s.LoadOrCreate("build-handlers", func() *storage.Role { return initial("build-handlers") })
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.LoadOrCreate("build-visit-owner", func() *storage.Role { return initial("build-visit-owner") })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Engine: e, Store: s, Initialize: initial}}).registerBuildRemaining(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(op string, data any) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 77, Module: "build", Operation: op, Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	wires := map[string]string{}
	encode := func(key string, response proto.Response) {
		t.Helper()
		b, err := msgpack.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(b)
	}
	for _, tc := range []struct {
		op   string
		data any
	}{
		{"buildOneKey", map[string]any{"buildId": int64(301), "type": int64(0), "usePopulation": "false"}},
		{"buildOneKeyMultiple", map[string]any{"buildId": int64(301), "multiple": int64(0), "usePopulation": false}},
		{"buildOneKeyMultiple", map[string]any{"buildId": int64(301), "multiple": int64(51), "usePopulation": false}},
		{"setElectrical", map[string]any{"tid": int64(301)}},
		{"setElectricalPriority", map[string]any{"tid": int64(401)}},
		{"triggerHomeless", map[string]any{"force": true}},
		{"getHomelessReward", nil},
		{"visit", map[string]any{"playerId": int64(-1)}},
	} {
		if out := call(tc.op, tc.data); out.Response.Code == nil {
			t.Fatalf("invalid %s accepted", tc.op)
		}
	}
	out := call("buildOneKeyMultiple", map[string]any{"buildId": int64(301), "multiple": int64(2), "usePopulation": false})
	if out.Response.Code != nil || out.Response.Sequence != 77 || len(out.Response.Changed) == 0 {
		t.Fatalf("legal request failed after refusals: %+v", out.Response)
	}
	cost := out.Response.Data.(map[string]any)["cost"].(map[string]int64)
	if cost["110005"] != 120 {
		t.Fatal("missing actual cost", cost)
	}
	encode("buildOneKeyMultiple", out.Response)
	before, err := s.LoadOrCreate(other.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	beforeBytes, _ := json.Marshal(before)
	out = call("visit", map[string]any{"playerId": other.ID})
	if out.Response.Code != nil {
		t.Fatal("visit failed", out.Response)
	}
	encode("visit", out.Response)
	data := out.Response.Data.(map[string]any)
	if len(data) != 1 {
		t.Fatal("private role fields leaked")
	}
	mirror := data["mirrors"].(map[string]any)
	builds := mirror["buildings"].([]any)
	if len(builds) == 0 || mirror["mapUnlock"] == nil {
		t.Fatal("mirror missing required UI fields")
	}
	for _, raw := range builds {
		b := raw.(map[string]any)
		if len(b) != 4 || b["res"] == nil || b["electric"] == nil {
			t.Fatal("client OtherLand fields missing", b)
		}
	}
	after, err := s.LoadOrCreate(other.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	afterBytes, _ := json.Marshal(after)
	if string(beforeBytes) != string(afterBytes) {
		t.Fatal("public visit persisted derived or private state")
	}
	if output := os.Getenv("SHIGUANG_BUILD_REMAINING_WIRE_OUTPUT"); output != "" {
		data, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
