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

func TestUnionHonorSimulationWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 31, 15, 30, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	suffix := fmt.Sprint(time.Now().UnixNano())
	world := "\x00honor-sim-world-" + suffix
	worldInitial := func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}
	m.registerUnionHonorWorld(reg, world)
	leader, guest := "honor-sim-owner-"+suffix, "honor-sim-guest-"+suffix
	initial := map[string]func() *storage.Role{world: worldInitial}
	sessions := map[string]*message.Session{}
	for _, account := range []string{leader, guest} {
		account := account
		initial[account] = func() *storage.Role { return user.Initial(account) }
		r, err := store.LoadOrCreate(account, initial[account])
		if err != nil {
			t.Fatal(err)
		}
		sessions[account] = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	}

	_, err = store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		for _, account := range []string{leader, guest} {
			r := rs[account]
			r.Set(gameplay.Key(2004, 6111), 1)
			r.Set(gameplay.Key(2004, 6112), 1)
			r.Set(gameplay.Key(13005, 101000), 1000)
			r.Set(1061, 1)
		}
		r := rs[leader]
		u := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{101: {ID: 101, Name: "honor test", Leader: r.ID, Flag: 1, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: leader, Job: 1}}}}}
		b, _ := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": b}
		return e.RecordUnionHonor(rs[world], rs, "actual-wire-result", 101, 25000, 160002)
	})
	if err != nil {
		t.Fatal(err)
	}
	wires := map[string]string{}
	call := func(account, op string, args any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(sessions[account], proto.Request{Sequence: 37, Module: "unionHonor", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out, err)
		}
		if want {
			raw, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(raw)
			if len(out.Pushes) == 0 || out.Pushes[0].OpCode != 611251 {
				t.Fatal("missing celebration push")
			}
			raw, err = msgpack.Marshal(out.Pushes[0])
			if err != nil {
				t.Fatal(err)
			}
			wires["push"] = base64.StdEncoding.EncodeToString(raw)
		}
		return out
	}
	for _, op := range []string{"getCurrentMonthRank", "getLastMonthRank", "getTotalRank", "getCurrentMonthRankRewards", "getLastMonthRankRewards", "getGroupUnions", "kiss"} {
		call(leader, op, nil, true)
	}
	call(leader, "kiss", nil, false)
	call(leader, "claim", map[string]any{"type": 1, "tid": 1}, true)
	call(leader, "celebrationEnter", map[string]any{"unionId": 101}, true)
	call(guest, "celebrationEnter", map[string]any{"unionId": 101}, true)
	purchase := call(leader, "redEnvelopeBuy", map[string]any{"tid": 127010}, true)
	packet := purchase.Response.Data.(map[string]any)["redEnvelope"].(*gameplay.HonorPacket)
	call(guest, "redEnvelope", map[string]any{"unionId": 101, "tid": 0, "index": 0}, true)
	call(guest, "redEnvelopeCount", map[string]any{"unionId": 101, "tid": 127010}, true)
	call(guest, "redEnvelopeGet", map[string]any{"unionId": 101, "id": packet.ID}, true)
	call(guest, "redEnvelopeFilter", map[string]any{"unionRedEnvelope": map[string]any{"101": []any{packet.ID}}}, true)
	call(guest, "redEnvelopeReceive", map[string]any{"unionId": 101, "id": packet.ID}, true)
	if os.Getenv("UNION_HONOR_VERIFY_DRAIN") != "" {
		found := false
		for _, p := range ctx.Drain(sessions[guest]) {
			if p.OpCode == 611252 {
				data, ok := p.Data.(map[string]any)
				if !ok {
					t.Fatal("internal notice reached wire", p)
				}
				current, ok := data["redEnvelope"].(*gameplay.HonorPacket)
				if !ok || len(current.ReceiveRecord) != 1 {
					t.Fatal("delayed push rolled back receive", data)
				}
				found = true
			}
		}
		if !found {
			t.Fatal("no delayed packet notice")
		}
	}
	call(guest, "redEnvelopeReceive", map[string]any{"unionId": 101, "id": packet.ID}, false)
	call(guest, "congratulate", map[string]any{"unionId": 101, "greetingIndex": 0}, true)
	now = now.Add(time.Hour)
	call(leader, "getLastMonthRank", nil, true)
	call(leader, "claimLastMonthRank", nil, true)
	call(leader, "claimLastMonthRank", nil, false)
	now = now.Add(24 * time.Hour)
	call(leader, "celebrationSettlement", map[string]any{"unionId": 101}, true)
	if len(wires) != 19 {
		t.Fatalf("need 18 route wires and push, got %d", len(wires))
	}
	if file := os.Getenv("UNION_HONOR_SIM_WIRE_OUT"); file != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if err := os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
