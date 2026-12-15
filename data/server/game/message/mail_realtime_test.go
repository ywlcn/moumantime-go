package message

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestMailRealtimeCommittedSessionsAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, er = storage.OpenConfig(file)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	store := open()
	defer store.Close()
	now := time.Now().UTC().Truncate(time.Second)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("mail-realtime-%d", time.Now().UnixNano())
	roleID := time.Now().UnixMilli()*100 + 31
	initial := func(name string) *storage.Role {
		id := roleID
		if name != account {
			id++
		}
		return &storage.Role{Account: name, ID: id, Attributes: map[string]any{"1061": int64(1), "12502004": int64(1)}}
	}
	for _, name := range []string{account, account + "-other"} {
		if _, err = store.Transaction(name, func() *storage.Role { return initial(name) }, func(*storage.Role) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	ctx := &Context{Store: store, Engine: engine, Initialize: initial}
	a := &Session{Account: account, RoleID: roleID, Authenticated: true}
	b := &Session{Account: account, RoleID: roleID, Authenticated: true}
	other := &Session{Account: account + "-other", RoleID: roleID + 1, Authenticated: true}
	poll := func(c *Context, s *Session) []proto.Push {
		t.Helper()
		pushes, er := c.PollRealtime(s)
		if er != nil {
			t.Fatal(er)
		}
		return pushes
	}
	quiet := func(c *Context, s *Session) {
		t.Helper()
		if pushes := poll(c, s); len(pushes) != 0 {
			t.Fatalf("unexpected mail notification: %+v", pushes)
		}
	}
	mailPush := func(c *Context, s *Session, opcode, count int) []*gameplay.Mail {
		t.Helper()
		pushes := poll(c, s)
		if len(pushes) != 1 || pushes[0].OpCode != opcode {
			t.Fatalf("want mail opcode %d, got %+v", opcode, pushes)
		}
		body, ok := pushes[0].Data.(map[string]any)
		if !ok {
			t.Fatalf("invalid mail push shape: %T", pushes[0].Data)
		}
		mails, ok := body["mailList"].([]*gameplay.Mail)
		if !ok || len(mails) != count {
			t.Fatalf("want %d mails, got %#v", count, body["mailList"])
		}
		return mails
	}
	for _, s := range []*Session{a, b, other} {
		quiet(ctx, s)
	}
	deliver := func(key string) (int64, error) {
		var uid int64
		_, er := store.Transaction(account, func() *storage.Role { return initial(account) }, func(r *storage.Role) error {
			var inner error
			uid, inner = engine.DeliverMail(r, key, 2, "", &gameplay.Award{IDs: []int64{100001}, Counts: []int64{17}})
			return inner
		})
		return uid, er
	}
	rollback := errors.New("rollback mail delivery")
	_, err = store.Transaction(account, func() *storage.Role { return initial(account) }, func(r *storage.Role) error {
		if _, er := engine.DeliverMail(r, "rolled-back", 2, "", nil); er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal("rollback did not propagate", err)
	}
	quiet(ctx, a)
	quiet(ctx, b)

	// A producer does not need a request, MarkChanged, or an admin callback.
	uid, err := deliver("system-award")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Session{a, b} {
		mails := mailPush(ctx, s, 552, 1)
		if mails[0].UID != uid || mails[0].Read || mails[0].Rewarded || mails[0].Annexes == nil {
			t.Fatal("new mail cannot drive native unread/attachment dot", mails[0])
		}
		quiet(ctx, s)
	}
	quiet(ctx, other)
	for _, s := range []*Session{
		{Account: account, RoleID: roleID},
		{Account: account, RoleID: roleID + 1, Authenticated: true},
		{Account: account, RoleID: roleID, Authenticated: true, CheckAuth: func() bool { return false }},
	} {
		quiet(ctx, s)
	}

	// Concurrent retries retain one committed UID and do not re-notify readers.
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, er := deliver("system-award")
			if er == nil && got != uid {
				er = fmt.Errorf("mail replay changed UID: %d -> %d", uid, got)
			}
			failures <- er
		}()
	}
	wg.Wait()
	close(failures)
	for er := range failures {
		if er != nil {
			t.Fatal(er)
		}
	}
	quiet(ctx, a)
	quiet(ctx, b)

	// A delayed observer must receive current state, never the original unread copy.
	late := &Session{Account: account, RoleID: roleID, Authenticated: true}
	_, err = store.Transaction(account, func() *storage.Role { return initial(account) }, func(r *storage.Role) error {
		_, er := engine.MailAction(r, "getReward", uid)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Session{a, b, late} {
		mails := mailPush(ctx, s, 552, 1)
		if !mails[0].Read || !mails[0].Rewarded {
			t.Fatal("delayed notification resurrected unread/reward state")
		}
		quiet(ctx, s)
	}
	_, err = store.Transaction(account, func() *storage.Role { return initial(account) }, func(r *storage.Role) error {
		_, er := engine.MailAction(r, "delete", uid)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Session{a, b, late} {
		mailPush(ctx, s, 551, 0)
		quiet(ctx, s)
	}
	if again, er := deliver("system-award"); er != nil || again != uid {
		t.Fatal("deleted source replayed", again, er)
	}
	quiet(ctx, a)

	// Expiry must remove mail with 551; 552 is an upsert and cannot delete it.
	if _, err = deliver("activity-compensation"); err != nil {
		t.Fatal(err)
	}
	mailPush(ctx, a, 552, 1)
	duration := cfg.Get("Mail", 2).N("duration")
	if duration <= 0 {
		t.Fatal("expiry fixture needs an expiring mail template")
	}
	now = now.Add(time.Duration(duration+1) * time.Second)
	mailPush(ctx, a, 551, 0)
	quiet(ctx, a)

	newUID, err := deliver("after-expiry")
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	reopened := open()
	defer reopened.Close()
	restarted := &Context{Store: reopened, Engine: engine, Initialize: initial}
	resumed := &Session{Account: account, RoleID: roleID, Authenticated: true}
	mails := mailPush(restarted, resumed, 552, 1)
	if mails[0].UID != newUID {
		t.Fatal("restart did not recover committed active mail")
	}
	quiet(restarted, resumed)
	loaded, err := reopened.LoadOrCreate(account, func() *storage.Role { return initial(account) })
	if err != nil || gameplay.Get(loaded, gameplay.Key(13005, 100001)) != 17 {
		t.Fatal("mail reward did not survive reopen exactly once", err)
	}
}
