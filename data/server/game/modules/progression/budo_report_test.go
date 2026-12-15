package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestBudoReportRouteIsReadOnlyAndPrivate(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := &message.Context{Store: s, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(1792400000, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: c}).registerBudoReport(reg)
	_, err = s.Transaction("budo-reader", func() *storage.Role { return user.Initial("budo-reader") }, func(r *storage.Role) error { r.ID = 1; r.Set(gameplay.Key(2004, 5070), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: "budo-reader", RoleID: 1, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "budo", Operation: "report", Data: map[string]any{"activityId": int64(864)}}
	out, err := reg.Dispatch(session, q)
	if err != nil || out.Response.Code != nil || len(out.Response.Data.(map[string]any)["reportMsgList"].([]gameplay.BudoReport)) != 0 {
		t.Fatal("empty report", err, out)
	}
	if len(out.Response.Changed) != 0 {
		t.Fatal("read query generated mutations")
	}
	q.Data.(map[string]any)["account"] = "another"
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("foreign account selector accepted", err)
	}
	delete(q.Data.(map[string]any), "account")
	session.RoleID = 2
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("wrong role accepted", err)
	}
	session.RoleID = 1
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("session broken after refusal", err)
	}
}
