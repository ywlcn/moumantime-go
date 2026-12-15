package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestWarEnergyRecoveryRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792900000, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const account = "war-energy-route"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, maker, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5006), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerConsumables(reg)
	call := func(seq int64, want bool) {
		t.Helper()
		out, er := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: seq, Module: "item", Operation: "recoverItem", Data: map[string]any{"tid": int64(101040)}})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("recovery response: %+v %v", out.Response, er)
		}
	}
	call(1, false)
	_, err = s.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5006), 1)
		r.Set(gameplay.Key(13005, 101040), 0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call(2, true)
	now = now.Add(300 * time.Second)
	call(3, true)
	call(4, true)
	r, err = s.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 101040)) != 1 || gameplay.Get(r, gameplay.Key(4005, 101040)) != now.Unix() {
		t.Fatal("wrong recovery amount or client anchor")
	}
}
