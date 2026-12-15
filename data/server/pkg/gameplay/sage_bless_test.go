package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSageBlessDailyCapAndSkip(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	world := &storage.Role{Attributes: map[string]any{}}
	sender := &storage.Role{ID: 1, Attributes: map[string]any{}}
	actor := &storage.Role{ID: 2, Attributes: map[string]any{}}
	for _, r := range []*storage.Role{sender, actor} {
		r.Set(1061, 1)
		r.Set(Key(2004, 941), true)
	}
	sender.Set(Key(12003, 1), now.Add(time.Hour).Unix())
	out, err := e.SageBless(world, sender, "sendBless", 0, false, "")
	if err != nil {
		t.Fatal(err)
	}
	id := out.(map[string]any)["blessId"].(int64)
	state(actor)["sage:bless-receive-day"] = (now.Unix() + 28800) / 86400
	actor.Set(4065, 1499)
	if _, err = e.SageBless(world, actor, "gainBless", id, false, ""); err != nil {
		t.Fatal(err)
	}
	if Get(actor, 4065) != 1500 || Get(actor, Key(13005, 101000)) != 1 {
		t.Fatal("daily cap exceeded")
	}
	if _, err = e.SageBless(world, actor, "gainBless", id, false, ""); !IsRefusal(err) {
		t.Fatal("duplicate claim")
	}
	// Locked players can explicitly discard notifications, but cannot collect.
	locked := &storage.Role{ID: 3, Attributes: map[string]any{}}
	locked.Set(1061, 1)
	if _, err = e.SageBless(world, locked, "gainBless", id, false, ""); !IsRefusal(err) {
		t.Fatal("locked reward")
	}
	if _, err = e.SageBless(world, locked, "gainBless", id, true, ""); err != nil {
		t.Fatal("locked skip", err)
	}
	if Get(locked, Key(13005, 101000)) != 0 || Get(locked, 3065) != id {
		t.Fatal("skip changed reward or lost progress")
	}
}
