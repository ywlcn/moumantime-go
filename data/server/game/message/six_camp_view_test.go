package message

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestSixCampProjectionCopyErrorAndLifecycle(t *testing.T) {
	cfg, e := gameconfig.Load("../../pkg/gameconfig/data")
	if e != nil {
		t.Fatal(e)
	}
	store, e := storage.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	init := func(a string) *storage.Role {
		return &storage.Role{ID: 1, Account: a, Attributes: map[string]any{"119147": 777, "63147": true, "99147": "label", "1001": 1}}
	}
	ctx := &Context{Store: store, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC) }}, Initialize: init}
	s := &Session{Account: "projection", RoleID: 1, Authenticated: true, SixCampViewActivity: 815, SixCampViewReset: true}
	frame := map[string]any{"t": int64(123), "changed": []any{int64(119147), int64(777), int64(1001), int64(1)}}
	before, _ := json.Marshal(frame)
	out, e := ctx.ProjectSixCampFrame(s, frame)
	if e != nil {
		t.Fatal(e)
	}
	after, _ := json.Marshal(frame)
	if string(before) != string(after) {
		t.Fatal("mutated shared frame")
	}
	if out.(map[string]any)["t"] != int64(123) {
		t.Fatal("lost unrelated field")
	}
	if _, e = ctx.ProjectSixCampFrame(s, proto.Response{Changed: []any{int64(119147)}}); e == nil {
		t.Fatal("malformed delta ignored")
	}
	_, e = store.Transaction("projection", func() *storage.Role { return init("projection") }, func(r *storage.Role) error {
		r.Data = map[string]json.RawMessage{"six-camp-peak:military": json.RawMessage(`{"Troops":12}`)}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ctx.ProjectSixCampFrame(s, frame); e == nil {
		t.Fatal("corrupt independent state hidden")
	}
	reg := NewRegistry()
	reg.Register("sixCamp", "enter", func(s *Session, q proto.Request) (Result, error) {
		return Result{Response: proto.Refuse(q.Sequence, "rejected")}, nil
	})
	reg.Dispatch(s, proto.Request{Module: "sixCamp", Operation: "enter", Data: map[string]any{"activityId": 812}})
	if s.SixCampViewActivity != 815 {
		t.Fatal("refusal switched view")
	}
	if out, e := ctx.ProjectSixCampFrame(&Session{}, frame); e != nil || out == nil {
		t.Fatal("default projection changed behavior")
	}
}
