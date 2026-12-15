package message

import (
	"shiguang/proto"
	"testing"
)

func TestChaosCityPageLifecycle(t *testing.T) {
	r := NewRegistry()
	s := &Session{Account: "one", RoleID: 11, Authenticated: true}
	ok := func(s *Session, q proto.Request) (Result, error) {
		return Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	}
	r.Register("chaosJourney", "cityWarInfo", ok)
	r.Register("chaosJourney", "cityWarLeave", ok)
	r.Register("user", "login", ok)
	q := proto.Request{Module: "chaosJourney", Operation: "cityWarInfo", Data: map[string]any{"activityId": int64(818)}}
	if _, err := r.Dispatch(s, q); err != nil {
		t.Fatal(err)
	}
	if s.ChaosCityPageRole != 11 || s.ChaosCityPageAccount != "one" {
		t.Fatal("entry not recorded")
	}
	r.routes["chaosJourney.cityWarInfo"] = func(s *Session, q proto.Request) (Result, error) {
		return Result{Response: proto.Refuse(q.Sequence, "test")}, nil
	}
	q.Data = map[string]any{"activityId": int64(817)}
	r.Dispatch(s, q)
	if s.ChaosCityPageRole != 11 {
		t.Fatal("failed request cleared page")
	}
	q.Module = "user"
	q.Operation = "login"
	r.Dispatch(s, q)
	if s.ChaosCityPageRole != 0 || s.ChaosCityPageAccount != "" {
		t.Fatal("login retained page")
	}
}
