package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFiveHillActivityChatScope(t *testing.T) {
	testPublishedActivityChatScope(t, "3-863", 5037)
}

func TestEvergrandeActivityChatScope(t *testing.T) {
	testPublishedActivityChatScope(t, "3-865", 6000)
}

func testPublishedActivityChatScope(t *testing.T, room string, unlock int64) {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792980300, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Account: "chat-check", Attributes: map[string]any{}}
	r.Set(1061, 1)
	if _, err = e.ChatScope(r, room); !IsRefusal(err) {
		t.Fatal("locked chat accepted", err)
	}
	r.Set(Key(2004, unlock), 1)
	first, err := e.ChatScope(r, room)
	if err != nil {
		t.Fatal(err)
	}
	r.Set(1061, 2)
	second, err := e.ChatScope(r, room)
	if err != nil || second == first {
		t.Fatal("server scopes mixed", err)
	}
	r.Set(1061, 1)
	now = now.Add(7 * 24 * time.Hour)
	next, err := e.ChatScope(r, room)
	if err != nil || next == first {
		t.Fatal("period scopes mixed", err)
	}
}
