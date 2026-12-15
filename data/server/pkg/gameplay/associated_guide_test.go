package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestAssociatedGuideUsesOwnedProgress(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	for _, item := range []struct {
		kind, key int64
		args      []any
	}{
		{37, Key(1023, 103000), []any{int64(103000)}},
		{1006, Key(28022, 102001), []any{}},
	} {
		con := []any{item.kind, item.args}
		if value, err := e.Value(r, con); err != nil || value != 0 {
			t.Fatal("unearned guide condition accepted", value, err)
		}
		r.Set(item.key, 1)
		if value, err := e.Value(r, con); err != nil || value != 1 {
			t.Fatal("earned guide condition rejected", value, err)
		}
	}
}

func TestActivityAndStoryGuidesRequireActualProgress(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	// cfg556 guide 5027 requires activity mark 144, not a mark on another activity.
	r.Set(Key(13010, 136), 1)
	if err = e.Guide(r, 5027); err == nil {
		t.Fatal("wrong activity satisfied guide")
	}
	r.Set(Key(13010, 144), 1)
	if err = e.Guide(r, 5027); err != nil {
		t.Fatal(err)
	}
	// A numeric counter must keep its threshold semantics, not become a bool.
	r.Set(Key(2112, 7), 3)
	if v, err := e.Value(r, []any{int64(82), []any{int64(4), int64(7)}}); err != nil || v != 3 {
		t.Fatal("school tier counter", v, err)
	}
	if err = e.Guide(r, 2024); err == nil {
		t.Fatal("unfinished story unlocked guide")
	}
	for _, pair := range [][2]int64{{100027, 1000}, {100028, 1000}, {100026, 300}} {
		r.Set(Key(13005, pair[0]), pair[1])
	}
	if v, err := e.Value(r, []any{int64(149), []any{int64(2)}}); err != nil || v != 1 {
		t.Fatal("client-computed story-ready state", v, err)
	}
	if _, err = e.FinishTimeTask(r, 2); err != nil {
		t.Fatal(err)
	}
	if err = e.Guide(r, 2024); err != nil {
		t.Fatal("historically unlocked guide refused after reward", err)
	}
	if v, err := e.Value(r, []any{int64(149), []any{int64(2)}}); err != nil || v != 0 {
		t.Fatal("completed story still shown as claimable", v, err)
	}
	if err = e.Guide(r, 2024); err != nil {
		t.Fatal("guide repeat should be harmless", err)
	}
}
