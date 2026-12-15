package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestAssistantFigureEffectsAreRebuilt(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(13005, 166002), 2)
	var giant, mate int64
	for _, g := range cfg.Tables["Giant"] {
		if g.N("soldier_type") == 1 {
			giant = g.N("tid")
			break
		}
	}
	for _, m := range cfg.Tables["Mate"] {
		if m.N("soldier_type") == 1 {
			mate = m.N("tid")
			break
		}
	}
	r.Set(Key(1023, mate), 1)
	base := Get(r, Key(2023, mate))
	if err := e.UpgradeAssistantFigure(r, 166002); err != nil {
		t.Fatal(err)
	}
	// Isolate figure bonuses from the newly leveled mate's own skills.
	r.Set(Key(1023, mate), 0)
	_, rate, err := e.giantDevelopmentBonus(r, giant, 0)
	r.Set(Key(1023, mate), 1)
	if err != nil || rate != 50 {
		t.Fatal("figure attack effect", rate, err)
	}
	if Get(r, Key(94099, mate)) != 200 || Get(r, Key(2023, mate)) != base {
		t.Fatal("figure charm changed base")
	}
	if err := e.MateDerived(r); err != nil || Get(r, Key(94099, mate)) != 200 {
		t.Fatal("relogin stacked charm", err)
	}
	if err := e.UpgradeAssistantFigure(r, 166002); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(1023, mate), 0)
	_, rate, err = e.giantDevelopmentBonus(r, giant, 1)
	r.Set(Key(1023, mate), 1)
	if err != nil || rate != 100 || Get(r, Key(94099, mate)) != 400 {
		t.Fatal("second level effects", rate, err)
	}
	r.Set(Key(13005, 166002), 1)
	r.Set(Key(8161, 166002), 1000000)
	if err := e.UpgradeAssistantFigure(r, 166002); err == nil || Get(r, Key(13005, 166002)) != 1 {
		t.Fatal("numeric limit charged")
	}
}
