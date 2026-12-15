package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestFireStoryCompletionAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 1)
	r.Set(1007, 1)
	if _, err := e.FinishTimeTask(r, 1); err == nil || Get(r, 1014) != 0 {
		t.Fatal("incomplete fire story accepted")
	}
	r.Set(Key(2020, 301), 3)
	r.Set(Key(13005, 100002), 200)
	r.Set(Key(1012, 103), 1)
	if _, err := e.FinishTimeTask(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, 1014) != 1 {
		t.Fatal("warming completion missing")
	}
	// Old saves retain the completed task, but omitted the minigame flag.
	delete(r.Attributes, "1014")
	r.Set(4031, 2)
	r.Set(2031, 1)
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var loaded storage.Role
	if err := json.Unmarshal(b, &loaded); err != nil {
		t.Fatal(err)
	}
	if err := e.Sync(&loaded); err != nil {
		t.Fatal(err)
	}
	if Get(&loaded, 1014) != 1 || Get(&loaded, 4031) != 2 || Get(&loaded, 2031) != 1 || Get(&loaded, Key(1031, 2)) != 0 {
		t.Fatal("migration lost warming or changed hunting progress")
	}
	if a, err := e.FinishTimeTask(&loaded, 1); err != nil || len(a.IDs) != 0 {
		t.Fatal("replay granted rewards", err)
	}
	uncompleted := &storage.Role{Attributes: map[string]any{}}
	reconcileFireStory(uncompleted)
	if Get(uncompleted, 1014) != 0 {
		t.Fatal("uncompleted save migrated")
	}
	// Objectives are met but the client never sent the minigame completion.
	// The cold-story overlay must still release so the story hunt can appear.
	ready := &storage.Role{Attributes: map[string]any{}}
	ready.Set(5001, 1)
	ready.Set(1007, 1)
	ready.Set(Key(2020, 301), 3)
	ready.Set(Key(3020, 301), 1)
	ready.Set(Key(13005, 100002), 200)
	ready.Set(Key(1012, 103), 1)
	ready.Set(4031, 2)
	if err := e.Sync(ready); err != nil {
		t.Fatal(err)
	}
	if Get(ready, 1014) != 1 || Get(ready, Key(6011, 1)) != 0 || Get(ready, 4031) != 2 {
		t.Fatal("ready fire story did not release the hunt", Get(ready, 1014), Get(ready, Key(6011, 1)), Get(ready, 4031))
	}
}
