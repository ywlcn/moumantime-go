package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestConfiguredMapChoicesAndReplay(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	recovery := &storage.Role{Attributes: map[string]any{}}
	e.RestoreChoiceEvents(recovery)
	if Get(recovery, Key(6010, 31)) != 0 {
		t.Fatal("locked choice restored")
	}
	recovery.Set(Key(11010, 2034), 1)
	e.RestoreChoiceEvents(recovery)
	if Get(recovery, Key(6010, 31)) != 1 || Get(recovery, Key(21010, 31)) == 0 || Get(recovery, Key(13005, 100000)) != 0 {
		t.Fatal("invalid pending choice recovery")
	}
	recovery.Set(Key(6010, 31), 2)
	e.RestoreChoiceEvents(recovery)
	if Get(recovery, Key(6010, 31)) != 2 {
		t.Fatal("active choice overwritten")
	}
	recovery.Set(Key(6010, 31), 0)
	recovery.Set(Key(23010, 31), 1)
	e.RestoreChoiceEvents(recovery)
	if Get(recovery, Key(6010, 31)) != 0 {
		t.Fatal("claimed choice reopened")
	}
	if len(cfg.Tables["ChooseEvent"]) != 57 {
		t.Fatal("choice config not loaded")
	}
	for _, choice := range cfg.Tables["ChooseEvent"] {
		id := choice.N("tid")
		for index, raw := range choice.A("options") {
			r := &storage.Role{Attributes: map[string]any{}}
			r.Set(Key(6010, id), 1)
			if err := e.MapState(r, id, 4); err == nil {
				t.Fatal("choice bypassed commit")
			}
			if _, err := e.MapChoose(r, id, int64(index)); err != nil {
				t.Fatalf("choice %d/%d: %v", id, index, err)
			}
			option := cfg.Get("ChooseEventOption", gameconfig.Number(raw))
			expected := map[int64]int64{}
			for i, item := range option.A("award_item") {
				expected[gameconfig.Number(item)] += gameconfig.Number(option.A("award_count")[i])
			}
			for item, count := range expected {
				if Get(r, Key(13005, item)) != count {
					t.Fatalf("choice %d reward %d", id, item)
				}
			}
			if Get(r, Key(6010, id)) != 4 || Get(r, Key(23010, id)) != 1 {
				t.Fatal("missing completion")
			}
			if _, err := e.MapChoose(r, id, int64(index)); err == nil {
				t.Fatal("repeated reward accepted")
			}
			if err := e.MapState(r, id, 4); err != nil {
				t.Fatal("completion acknowledgement refused", err)
			}
		}
	}
	r := &storage.Role{Attributes: map[string]any{}}
	if _, err := e.MapChoose(r, 30, 0); err == nil {
		t.Fatal("locked guide accepted")
	}
	r.Set(Key(11010, 2004), 1)
	if _, err := e.MapChoose(r, 30, 2); err == nil {
		t.Fatal("invalid option accepted")
	}
	if _, err := e.MapChoose(r, 30, 0); err != nil {
		t.Fatal("guide initialization", err)
	}
}
