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
)

func TestSchoolAllSeatGatesAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := "school-seat-owner"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "school", Operation: "seatUnlock", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("seat %v %v %v", data, out.Response.Code, err)
		}
	}
	set := func(id, value int64) {
		t.Helper()
		_, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(id, value); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	call(map[string]any{"tid": 1011}, false)
	set(gameplay.Key(2004, 3101), 1)
	call(map[string]any{"tid": 1011}, false)
	for _, row := range cfg.Tables["SchoolSeat"] {
		id, school := row.N("tid"), row.N("school")
		con := row.A("unlock_con")
		args := con[1].([]any)
		level := gameconfig.Number(args[0])
		set(gameplay.Key(1112, school), 1)
		set(gameplay.Key(2112, school), level-1)
		call(map[string]any{"tid": id}, false)
		set(gameplay.Key(2112, school), level)
		call(map[string]any{"tid": id}, true)
		call(map[string]any{"tid": id}, true)
	}
	call(map[string]any{"tid": 999999}, false)
	call(map[string]any{"tid": 1011, "level": 10}, false)
	call(map[string]any{"tid": 1011.5}, false)
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range cfg.Tables["SchoolSeat"] {
		if gameplay.Get(p, gameplay.Key(4112, row.N("tid"))) != 1 || gameplay.Get(p, gameplay.Key(5112, row.N("tid"))) != 0 {
			t.Fatal("seat not durable or occupied without appointment")
		}
	}
}
