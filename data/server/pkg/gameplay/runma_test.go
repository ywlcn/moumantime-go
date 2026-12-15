package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestRunMaHistoryCursorAndReadOnly(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 123, Attributes: map[string]any{}}
	r.Set(1061, 88)
	r.Set(1007, 3)
	scope, err := e.ChatScope(r, "6-")
	if err != nil {
		t.Fatal(err)
	}
	room := ChatInitial(scope)
	if err = e.RunMaAge(room, r, 2); err != nil {
		t.Fatal(err)
	}
	list, last, err := e.RunMaList(room, 0)
	if err != nil || len(list) != 1 || last != 1 {
		t.Fatal(list, last, err)
	}
	entry := list[0].(map[string]any)
	if entry["tid"] != int64(1) || entry["args"].([]string)[0] != "123" {
		t.Fatal(entry)
	}
	if err = e.RunMaAge(room, r, 3); err != nil {
		t.Fatal(err)
	}
	list, last, err = e.RunMaList(room, 1)
	if err != nil || len(list) != 0 || last != 1 {
		t.Fatal("duplicate", list, last, err)
	}
	if _, err = e.ChatSend(room, r, "6-", "fake", 1); !IsRefusal(err) {
		t.Fatal("client could publish", err)
	}
	for i := 0; i < 60; i++ {
		if err = e.RunMaAge(room, r, 2); err != nil {
			t.Fatal(err)
		}
	}
	list, last, err = e.RunMaList(room, 0)
	if err != nil || len(list) != 50 || last != 61 {
		t.Fatal("history bound", len(list), last, err)
	}
	if _, _, err = e.RunMaList(room, -1); !IsRefusal(err) {
		t.Fatal("negative cursor")
	}
}
