package message

import (
	"shiguang/proto"
	"testing"
)

func TestDrainAuthenticatesOnlyBeforeDelivering(t *testing.T) {
	c := &Context{}
	checks := 0
	allowed := true
	s := &Session{Account: "a", RoleID: 1, Authenticated: true, CheckAuth: func() bool { checks++; return allowed }}
	if len(c.Drain(s)) != 0 || checks != 0 {
		t.Fatal("empty queue queried auth")
	}
	c.BroadcastResult(s, []proto.Push{{Sequence: -3, OpCode: 1007}})
	if len(c.Drain(s)) != 0 || checks != 0 || s.PushAfter == 0 {
		t.Fatal("own already-sent push queried auth or left cursor behind")
	}
	c.Enqueue("a", proto.Push{Sequence: -3, OpCode: 1008})
	allowed = false
	before := s.PushAfter
	if len(c.Drain(s)) != 0 || checks != 1 || s.PushAfter != before {
		t.Fatal("revoked session consumed or received private push")
	}
	allowed = true
	if got := c.Drain(s); len(got) != 1 || got[0].OpCode != 1008 || checks != 2 {
		t.Fatal("valid peer lost pending push")
	}
	if len(c.Drain(s)) != 0 || checks != 2 {
		t.Fatal("consumed queue queried auth")
	}
	reg := NewRegistry()
	called := false
	reg.Register("test", "read", func(*Session, proto.Request) (Result, error) { called = true; return Result{}, nil })
	allowed = false
	out, err := reg.Dispatch(s, proto.Request{Module: "test", Operation: "read", Sequence: 1})
	if err != nil || out.Response.Code == nil || called || checks != 3 {
		t.Fatal("incoming request bypassed revocation")
	}
}
