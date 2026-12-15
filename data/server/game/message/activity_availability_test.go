package message

import (
	"shiguang/pkg/gameplay"
	"shiguang/proto"
	"testing"
)

func TestClosedActivityRequestsRefuseBeforeMutation(t *testing.T) {
	r := NewRegistry()
	e := &gameplay.Engine{ClosedActivities: gameplay.ProductionActivityClosures()}
	r.ActivityClosed = e.ActivityClosed
	calls := 0
	for _, route := range [][2]string{{"sixCamp", "enter"}, {"activity", "buyMall"}, {"rank", "list"}} {
		r.Register(route[0], route[1], func(_ *Session, q proto.Request) (Result, error) {
			calls++
			return Result{Response: proto.Response{Sequence: q.Sequence}}, nil
		})
	}
	s := &Session{Authenticated: true}
	for _, id := range []int64{812, 859, 860, 861} {
		for _, route := range [][2]string{{"sixCamp", "enter"}, {"activity", "buyMall"}, {"rank", "list"}} {
			result, err := r.Dispatch(s, proto.Request{Sequence: 7, Module: route[0], Operation: route[1], Data: map[string]any{"activityId": id}})
			if err != nil || result.Response.Code == nil {
				t.Fatalf("closed request accepted %d %v", id, err)
			}
		}
	}
	if calls != 0 {
		t.Fatal("closed request reached mutation")
	}
	result, err := r.Dispatch(s, proto.Request{Sequence: 8, Module: "rank", Operation: "list", Data: map[string]any{"activityId": int64(815)}})
	if err != nil || result.Response.Code != nil || calls != 1 {
		t.Fatal("neighbor route closed")
	}
}
