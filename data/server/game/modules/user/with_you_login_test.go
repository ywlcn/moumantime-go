package user

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestWithYouLoginSnapshotBeforeActivity(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	const account = "with-you-login"
	world := gameplay.WithYouWorldAccount(1)
	roles, err := store.TransactionMany(map[string]func() *storage.Role{account: func() *storage.Role { return Initial(account) }, world: func() *storage.Role { return gameplay.WithYouWorldInitial(world) }}, func(rs map[string]*storage.Role) error {
		r := rs[account]
		r.Set(gameplay.Key(2004, 5026), 1)
		_, er := e.WithYou(rs[world], r, nil, "firstEnter", nil)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	id := roles[account].ID
	ctx := &message.Context{Store: store, Engine: e, Initialize: Initial, ValidateTicket: func(token string, v int64) (string, bool) { return account, token == "test" && v == id }}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	for i := 0; i < 2; i++ {
		out, er := reg.Dispatch(&message.Session{}, proto.Request{Sequence: 1, Module: "user", Operation: "login", Data: map[string]any{"playerId": id, "token": "test"}})
		if er != nil || out.Response.Code != nil {
			t.Fatal(er, out.Response.Code)
		}
		seen := false
		for _, p := range out.BeforeResponse {
			if p.OpCode == 2050001 {
				seen = true
				if p.Data.(map[string]any)["me"] == nil {
					t.Fatal("lost entered member")
				}
			}
			if p.OpCode == 1001 && !seen {
				t.Fatal("activity before withyou snapshot")
			}
		}
		if !seen {
			t.Fatal("no bootstrap")
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	r, _, err := (&Module{Context: ctx}).withYouLogin(roles[account])
	if err != nil || gameplay.Get(r, gameplay.Key(4144, 838)) != 0 {
		t.Fatal("weekly flag", err)
	}
}
