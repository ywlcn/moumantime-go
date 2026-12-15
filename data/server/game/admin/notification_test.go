package admin

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
)

func TestAdminOnlineNotifications(t *testing.T) {
	cfg, err := gameconfig.Load("../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func(string) *storage.Role {
		return &storage.Role{Account: "notify", ID: 123, Attributes: map[string]any{"1061": int64(1), "12502004": int64(1)}}
	}
	if _, err = s.Transaction("notify", func() *storage.Role { return init("notify") }, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	ctx := &message.Context{Store: s, Engine: e, Initialize: init}
	h := &Handler{Store: s, Engine: e, ServerID: 1, Committed: ctx.AdminCommitted}
	a := &message.Session{Authenticated: true, Account: "notify", RoleID: 123}
	b := &message.Session{Authenticated: true, Account: "other", RoleID: 456}
	c := Command{RoleID: 123, RequestID: "notify-voucher-0001", Operator: "test", Reason: "notification test", Operation: "voucher", Amount: 9}
	if _, err = h.Execute(c); err != nil {
		t.Fatal(err)
	}
	dt, err := ctx.PollChanges(a)
	if err != nil || len(dt) == 0 {
		t.Fatal("online assets not refreshed", err)
	}
	if dt, err = ctx.PollChanges(b); err != nil || len(dt) != 0 {
		t.Fatal("cross-account refresh", err)
	}
	before := ctx.NotificationCursor()
	c.Amount = -1
	c.RequestID = "notify-invalid-0001"
	if _, err = h.Execute(c); err == nil {
		t.Fatal("invalid grant accepted")
	}
	if ctx.NotificationCursor() != before {
		t.Fatal("failed write notified")
	}
	c = Command{RoleID: 123, RequestID: "notify-mail-000001", Operator: "test", Reason: "notification test", Operation: "mail", Title: "test", Content: "test", Items: []int64{101000}, Counts: []int64{3}}
	if _, err = h.Execute(c); err != nil {
		t.Fatal(err)
	}
	// Claim before draining: a delayed notification must show the latest state.
	_, err = s.Transaction("notify", func() *storage.Role { return init("notify") }, func(r *storage.Role) error { _, err := e.MailAction(r, "getReward", 1); return err })
	if err != nil {
		t.Fatal(err)
	}
	pushes, err := ctx.PollRealtime(a)
	if err != nil || len(pushes) != 1 || pushes[0].OpCode != 552 {
		t.Fatal("mail push missing", pushes)
	}
	mails := pushes[0].Data.(map[string]any)["mailList"].([]*gameplay.Mail)
	if len(mails) != 1 || !mails[0].Rewarded {
		t.Fatal("stale mail state")
	}
	next, err := ctx.PollRealtime(a)
	if err != nil || len(next) != 0 || len(ctx.Drain(b)) != 0 {
		t.Fatal("duplicate or leaked mail")
	}
}
