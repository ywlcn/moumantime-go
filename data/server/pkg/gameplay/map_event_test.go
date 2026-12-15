package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestGuideMapEventInitializationAndReward(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.MapPosition(r, 27, 20); err == nil {
		t.Fatal("locked guide created event")
	}
	r.Set(Key(11010, 1020), 1)
	if err = e.MapPosition(r, 27, 999); err == nil {
		t.Fatal("invalid position accepted")
	}
	if err = e.MapPosition(r, 27, 20); err != nil {
		t.Fatal(err)
	}
	if err = e.MapState(r, 27, 4); err != nil {
		t.Fatal(err)
	}
	a, err := e.MapAward(r, 27)
	if err != nil || a == nil {
		t.Fatalf("reward %v %v", a, err)
	}
	before := Get(r, Key(13005, 100000))
	if before != 40 {
		t.Fatalf("reward count %d", before)
	}
	a, err = e.MapAward(r, 27)
	if err != nil || a == nil || len(a.IDs) != 0 || Get(r, Key(13005, 100000)) != before {
		t.Fatal("repeat reward not idempotent")
	}
	if err = e.MapState(r, 999999, 1); err == nil {
		t.Fatal("unknown event accepted")
	}
}
