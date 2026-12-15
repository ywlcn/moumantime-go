package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestPeopleAutomaticRoutesAndSettlement(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	const account = "people-routes"
	init := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, init, func(r *storage.Role) error {
		r.Set(5001, 29)
		r.Set(gameplay.Key(3020, 301), 1)
		r.Set(gameplay.Key(2020, 301), 6)
		r.Set(gameplay.Key(2004, 142), 1)
		r.Set(gameplay.Key(2004, 162), 1)
		r.Set(gameplay.Key(13005, 100002), 1000)
		r.Set(gameplay.Key(13005, 110124), 3)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call := func(op string, args any, ok bool) {
		t.Helper()
		res, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "build", Operation: op, Data: args})
		if er != nil || (res.Response.Code == nil) != ok {
			t.Fatalf("%s %v %v", op, res.Response.Code, er)
		}
	}
	call("autoSummon", map[string]any{"check": "true"}, false)
	call("autoSummon", map[string]any{"check": true}, true)
	call("summonPeople", map[string]any{"count": int64(1)}, false)
	call("useSummonCard", map[string]any{"count": int64(0)}, false)
	call("useSummonCard", map[string]any{"count": int64(1)}, true)
	call("usePeopleAdd", nil, true)
	now = now.Add(2 * time.Second)
	call("settleResInc", nil, true)
	call("settleResInc", nil, true)
	r, err = s.LoadOrCreate(account, init)
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 100000)) != 220 || gameplay.Get(r, 7002) != 0 || gameplay.Get(r, 22002) != 2 {
		t.Fatal("real route settlement", err)
	}
	call("autoSummon", map[string]any{"check": false}, true)
	call("autoCardSummon", map[string]any{"check": true}, true)
	now = now.Add(time.Second)
	call("settleResInc", nil, true)
	r, err = s.LoadOrCreate(account, init)
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 100000)) != 320 || gameplay.Get(r, 7002) != 100 || gameplay.Get(r, gameplay.Key(13005, 110124)) != 1 {
		t.Fatal("automatic card refill", err)
	}
}
