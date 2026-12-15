package message

import (
	"encoding/json"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestWarKillNoticeDrainCurrentScope(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func(acc string) *storage.Role {
		r := &storage.Role{Account: acc, ID: 22, Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
		r.Set(1052, 10)
		r.Set(63041, 2)
		r.Set(36041, 100)
		r.Set(71041, 2)
		r.Data["war:world-clock"] = json.RawMessage(`{"World":"world","Opened":1}`)
		return r
	}
	c := &Context{Store: s, Engine: &gameplay.Engine{}, Initialize: init}
	if _, err := s.LoadOrCreate("a", func() *storage.Role { return init("a") }); err != nil {
		t.Fatal(err)
	}
	a := &Session{Account: "a", RoleID: 22, Authenticated: true}
	b := &Session{Account: "a", RoleID: 22, Authenticated: true}
	p := &gameplay.WarKillPush{Account: "a", World: "world", Union: 10, Events: []gameplay.WarKillEvent{{Sequence: 1, Round: 2, Start: 100, Map: 2, Notice: gameplay.WarKillNotice{PlayerID: 22, DiePlayerID: 33, UnionID: 10, DieUnionID: 20, Count: 5}}}}
	c.Enqueue("a", proto.Push{OpCode: 80090112, Data: p})
	for _, sess := range []*Session{a, b} {
		out := c.Drain(sess)
		if len(out) != 1 || out[0].Data.([]gameplay.WarKillNotice)[0].Count != 5 {
			t.Fatal(out)
		}
		if len(c.Drain(sess)) != 0 {
			t.Fatal("duplicate milestone")
		}
	}
	for _, key := range []int64{1052, 63041, 36041, 71041} {
		c.Enqueue("a", proto.Push{OpCode: 80090112, Data: p})
		_, err = s.TransactionMany(map[string]func() *storage.Role{"a": func() *storage.Role { return init("a") }}, func(rs map[string]*storage.Role) error { rs["a"].Set(key, 999); return nil })
		if err != nil {
			t.Fatal(err)
		}
		if out := c.Drain(a); len(out) != 0 {
			t.Fatalf("stale scope %d: %+v", key, out)
		}
		_, err = s.TransactionMany(map[string]func() *storage.Role{"a": func() *storage.Role { return init("a") }}, func(rs map[string]*storage.Role) error { rs["a"].Set(key, gameplay.Get(init("a"), key)); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
}
