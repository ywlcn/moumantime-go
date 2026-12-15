package message

import (
	"errors"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

type scopedRealtimeFixture struct{ fail bool }

func (*scopedRealtimeFixture) SharedAccount() string { return "scoped-world" }
func (p *scopedRealtimeFixture) RefreshForRole(_ *gameplay.Engine, world, role *storage.Role) (int, any, error) {
	if p.fail {
		return 0, nil, errors.New("refresh unavailable")
	}
	if gameplay.Get(world, 1) != gameplay.Get(role, 1) {
		return 0, nil, nil
	}
	return 28870, map[string]any{"version": gameplay.Get(world, 1)}, nil
}

func TestScopedRealtimeDrainCommittedScopeAndRetry(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	initial := func(account string) *storage.Role {
		return &storage.Role{Account: account, ID: 11, Attributes: map[string]any{"1": int64(1)}}
	}
	makers := map[string]func() *storage.Role{"a": func() *storage.Role { return initial("a") }, "scoped-world": func() *storage.Role { return initial("scoped-world") }}
	if _, err := store.TransactionMany(makers, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	c := &Context{Store: store, Engine: &gameplay.Engine{}, Initialize: initial}
	a := &Session{Account: "a", RoleID: 11, Authenticated: true}
	b := &Session{Account: "a", RoleID: 11, Authenticated: true}
	p := &scopedRealtimeFixture{fail: true}
	c.Enqueue("a", proto.Push{Sequence: -3, OpCode: 28870, Data: p})
	if len(c.Drain(a)) != 0 || a.PushAfter != 0 {
		t.Fatal("failed refresh consumed pending notice")
	}
	p.fail = false
	for _, session := range []*Session{a, b} {
		got := c.Drain(session)
		if len(got) != 1 || got[0].Data.(map[string]any)["version"] != int64(1) {
			t.Fatal("window lost current notice", got)
		}
		if len(c.Drain(session)) != 0 {
			t.Fatal("window replayed notice")
		}
	}
	c.Enqueue("a", proto.Push{Sequence: -3, OpCode: 28870, Data: p})
	if _, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs["a"].Set(1, 2); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(c.Drain(a)) != 0 {
		t.Fatal("stale scope delivered")
	}
	b.RoleID = 12
	if len(c.Drain(b)) != 0 {
		t.Fatal("replaced role delivered")
	}
}
