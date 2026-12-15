package user

import (
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestUnionHonorLoginSnapshotOrder(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	account := "honor-login-test"
	world := "\x00system/unions"
	init := map[string]func() *storage.Role{account: func() *storage.Role { return Initial(account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}}
	roles, err := store.TransactionMany(init, func(rs map[string]*storage.Role) error {
		r := rs[account]
		r.Set(1061, 1)
		u := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{101: {ID: 101, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: account, Job: 1}}}}}
		raw, _ := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return e.RecordUnionHonor(rs[world], rs, "login-fixture-result", 101, 25000, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	id := roles[account].ID
	ctx := &message.Context{Store: store, Engine: e, Initialize: Initial, ValidateTicket: func(token string, roleID int64) (string, bool) {
		return account, token == "honor-ticket" && roleID == id
	}}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.RegisterHandlers(reg)
	session := &message.Session{}
	out, err := reg.Dispatch(session, proto.Request{Sequence: 37, Module: "user", Operation: "login", Data: map[string]any{"playerId": id, "token": "honor-ticket"}})
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	for _, p := range out.BeforeResponse {
		if p.OpCode == 611251 {
			t.Fatal("celebration unexpectedly before login response")
		}
	}
	count := 0
	for _, p := range out.Pushes {
		if p.OpCode == 611251 {
			count++
			data := p.Data.(map[string]any)
			if len(data["celebrationList"].([]any)) != 1 || data["lockUnionId"] != int64(101) {
				t.Fatal(data)
			}
			if file := os.Getenv("UNION_HONOR_LOGIN_WIRE_OUT"); file != "" {
				raw, err := msgpack.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(file, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if count != 1 {
		t.Fatalf("need one celebration bootstrap, got %d", count)
	}
	r, err := store.LoadOrCreate(account, init[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 41051) != 25000 || gameplay.Get(r, gameplay.Key(2004, 6112)) != 0 {
		t.Fatal("login awarded honor or force unlocked celebration")
	}
}
