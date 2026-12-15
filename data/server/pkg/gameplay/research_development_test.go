package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestAdvancedResearchCostsPrerequisitesAndFreeAcceleration(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for _, module := range []string{"mastery", "craft"} {
		t.Run(module, func(t *testing.T) {
			r := &storage.Role{ID: 1, Attributes: map[string]any{}}
			id, mod, active, end, level := int64(101), int64(5001), int64(2107), int64(5107), int64(3107)
			row := cfg.Get("MasteryLv", 10100)
			items, counts := "cost_item", "cost_count"
			if module == "craft" {
				id, mod, active, end, level = 2, 8010, 1311, 4311, 2311
				row = e.craftLevel(id, 0)
				items, counts = "costs", "costs_count"
			}
			if err = e.AdvancedResearch(r, module, "nodeUpgradeStart", id, false); err == nil {
				t.Fatal("locked module accepted")
			}
			r.Set(Key(2004, mod), 1)
			r.Set(1007, 1)
			r.Set(Key(13005, 101000), 500)
			if err = e.AdvancedResearch(r, module, "nodeUpgradeStart", id, false); err == nil {
				t.Fatal("missing materials accepted")
			}
			for i, item := range row.A(items) {
				r.Set(Key(13005, gameconfig.Number(item)), gameconfig.Number(row.A(counts)[i])*2)
			}
			if err = e.AdvancedResearch(r, module, "nodeUpgradeStart", id, false); err != nil {
				t.Fatal(err)
			}
			for i, item := range row.A(items) {
				if Get(r, Key(13005, gameconfig.Number(item))) != gameconfig.Number(row.A(counts)[i]) {
					t.Fatal("incorrect cost")
				}
			}
			if err = e.AdvancedResearch(r, module, "nodeUpgradeFinish", 0, false); err == nil {
				t.Fatal("finished early")
			}
			before := Get(r, end)
			if err = e.AdvancedResearch(r, module, "speedUpAd", 0, false); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(13005, 101000)) != 500 || Get(r, end) != max(now.Unix(), before-1800) {
				t.Fatal("free acceleration charged or wrong time")
			}
			if Get(r, end) > now.Unix() {
				if err = e.AdvancedResearch(r, module, "speedUpAd", 0, false); err == nil {
					t.Fatal("free cooldown bypass")
				}
			}
			now = time.Unix(Get(r, end), 0)
			if err = e.AdvancedResearch(r, module, "nodeUpgradeFinish", 0, false); err != nil {
				t.Fatal(err)
			}
			if Get(r, active) != 0 || Get(r, Key(level, id)) != 1 {
				t.Fatal("research completion missing")
			}
			if err = e.AdvancedResearch(r, module, "nodeUpgradeFinish", 0, false); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(level, id)) != 1 {
				t.Fatal("duplicate finish upgraded twice")
			}
		})
	}
}

func TestMasteryAgeAndSkillModifiers(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Attributes: map[string]any{}}
	r.Set(Key(2004, 5001), 1)
	r.Set(1007, 1)
	if err = e.AdvancedResearch(r, "mastery", "ageUpgrade", 1, false); err == nil {
		t.Fatal("age upgrade without all nodes")
	}
	for _, row := range cfg.Tables["Mastery"] {
		if row.N("age") == 1 {
			r.Set(Key(3107, row.N("tid")), 1)
		}
	}
	if err = e.AdvancedResearch(r, "mastery", "ageUpgrade", 1, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(14107, 1)) != 1 {
		t.Fatal("age level not persisted")
	}
	if err = e.AdvancedResearch(r, "mastery", "ageUpgrade", 1, false); err == nil {
		t.Fatal("age requirements not checked again")
	}
	var applied int64
	if err = e.researchEffects(r, func(effect, arg, value int64) error { applied++; return nil }); err != nil || applied == 0 {
		t.Fatal("research skills not derived")
	}
}
