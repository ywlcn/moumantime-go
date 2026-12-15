package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
)

func TestActivityGuideLocalUIConditionsAndPersistence(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{ID: 17271, Attributes: map[string]any{}}
	r.Set(Key(2004, 5033), 1)
	r.Set(Key(2004, 8032), 1)
	r.Set(Key(13005, 105004), 5)
	for _, id := range []int64{5153, 7271, 7272} {
		if err := e.Guide(r, id); err != nil {
			t.Fatalf("guide %d: %v", id, err)
		}
		if Get(r, Key(11010, id)) != 1 {
			t.Fatalf("guide %d not persisted", id)
		}
	}
	if Get(r, 1110) != 0 || Get(r, 2110) != 0 || Get(r, 62063) != 0 || Get(r, Key(13005, 105004)) != 5 || len(r.Data) != 0 || len(r.State) != 0 {
		t.Fatal("completion changed UI focus, inventory or gameplay progress")
	}
	for _, con := range []any{[]any{int64(214), []any{}}, []any{int64(1070), []any{int64(188)}}} {
		ok, err := e.Check(r, con, 0)
		if err != nil || ok {
			t.Fatal("general reward condition was loosened", ok, err)
		}
	}
	if err := e.Guide(r, 5017); !IsRefusal(err) {
		t.Fatal("old type121 voyage guide incorrectly accepted", err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var loaded storage.Role
	if err = json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	loaded.Set(Key(2004, 5033), 0)
	loaded.Set(Key(2004, 8032), 0)
	loaded.Set(Key(13005, 105004), 0)
	for _, id := range []int64{5153, 7271, 7272} {
		if err = e.Guide(&loaded, id); err != nil || Get(&loaded, Key(11010, id)) != 1 {
			t.Fatalf("completed guide %d lost after reload: %v", id, err)
		}
	}
}

func TestActivityGuidePreservesUnlockAndInventoryRefusals(t *testing.T) {
	e := teamPveTestEngine(t)
	for _, scenario := range []struct {
		id, unlock, feathers int64
	}{{5153, 0, 0}, {7271, 0, 0}, {7272, 0, 5}, {7272, 8032, 0}} {
		r := &storage.Role{ID: 17272, Attributes: map[string]any{}}
		if scenario.unlock > 0 {
			r.Set(Key(2004, scenario.unlock), 1)
		}
		r.Set(Key(13005, 105004), scenario.feathers)
		before, _ := json.Marshal(r)
		if err := e.Guide(r, scenario.id); !IsRefusal(err) {
			t.Fatalf("accepted ineligible guide %+v: %v", scenario, err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatalf("guide refusal changed role: %+v", scenario)
		}
	}
	r := &storage.Role{Attributes: map[string]any{}}
	for _, tc := range []struct {
		id, kind int64
		args     []any
	}{{5017, 159, nil}, {7271, 1070, []any{int64(189)}}, {5153, 214, []any{int64(1)}}, {7272, 29, []any{int64(1), int64(105004)}}} {
		if handled, _ := e.requireActivityGuide(r, tc.id, tc.kind, tc.args); handled {
			t.Fatalf("overbroad guide special case: %+v", tc)
		}
	}
}
