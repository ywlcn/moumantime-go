package message

import (
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestMultiWindowNotificationsEachSessionReceivesOnce(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c := &Context{Store: store, Initialize: func(account string) *storage.Role {
		return &storage.Role{Account: account, ID: 123, Attributes: map[string]any{"1001": int64(123)}}
	}}
	a := &Session{Account: "same", Authenticated: true}
	b := &Session{Account: "same", Authenticated: true}
	other := &Session{Account: "other", Authenticated: true}
	c.MarkChanged("same")
	for _, s := range []*Session{a, b} {
		dt, err := c.PollChanges(s)
		if err != nil || len(dt) == 0 {
			t.Fatal("window lost state refresh", err)
		}
		dt, err = c.PollChanges(s)
		if err != nil || len(dt) != 0 {
			t.Fatal("duplicate refresh", err)
		}
	}
	if dt, err := c.PollChanges(other); err != nil || len(dt) != 0 {
		t.Fatal("cross-account state leak", err)
	}
	c.Enqueue("same", proto.Push{OpCode: 551, Data: map[string]any{"mailList": []any{}}})
	for _, s := range []*Session{a, b} {
		pushes := c.Drain(s)
		if len(pushes) != 1 || pushes[0].OpCode != 551 {
			t.Fatal("window lost notification", pushes)
		}
		if len(c.Drain(s)) != 0 {
			t.Fatal("duplicate notification")
		}
	}
	if len(c.Drain(other)) != 0 {
		t.Fatal("cross-account notification leak")
	}
	// The sender already receives its direct response/push; peer windows receive
	// the broadcast once without draining a different window's copy.
	c.enqueueExcept("same", proto.Push{OpCode: 2090001}, a)
	if len(c.Drain(a)) != 0 || len(c.Drain(b)) != 1 {
		t.Fatal("sender exclusion or peer broadcast")
	}
	reconnected := &Session{Account: "same", Authenticated: true, PushAfter: c.NotificationCursor()}
	if len(c.Drain(reconnected)) != 0 {
		t.Fatal("reconnect replayed old transient event")
	}
	c.Enqueue("same", proto.Push{OpCode: 1007})
	if len(c.Drain(reconnected)) != 1 || len(c.Drain(a)) != 1 || len(c.Drain(b)) != 1 {
		t.Fatal("new event was lost across reconnect")
	}
}
