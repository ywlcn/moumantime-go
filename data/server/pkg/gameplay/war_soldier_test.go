package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWarSoldierActualProjectionSourceRemovalAndOriginalFixture(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(62099, 9000000000000)
	for _, row := range cfg.Tables["SoldierType"] {
		kind := row.N("tid")
		r.Set(Key(2021, kind), gameconfig.Number(row.A("soldier_list")[0]))
		r.Set(Key(90041, kind), 1000)
		r.Set(Key(59041, kind), 7)
	}
	base, err := e.WarSoldierProjection(r, 1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	r.Set(Key(1012, 438), true)
	r.Set(Key(3107, 101), 3)
	before, err := e.WarSoldierProjection(r, 1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if before.Attack <= base.Attack || before.HP <= base.HP || before.MasteryRate != 30 || len(before.Sources) != 3 {
		t.Fatal("actual tech/mastery sources", before)
	}
	r.Set(62041, 1)
	fixtures := []WarSoldierStats{}
	for _, kind := range []int64{1, 2, 3, 4} {
		p, er := e.WarSoldierProjection(r, kind, Get(r, Key(90041, kind)))
		if er != nil {
			t.Fatal(er)
		}
		if p.TrainFlat != 55000 || p.TrainRate != 18 {
			t.Fatal("segmented original training", p)
		}
		fixtures = append(fixtures, p)
	}
	again, err := e.WarSoldierProjection(r, 1, 1000)
	if err != nil || again.Power != fixtures[0].Power {
		t.Fatal("rebuild stacked", err)
	}
	r.Set(Key(1012, 438), false)
	r.Set(Key(3107, 101), 0)
	removed, err := e.WarSoldierProjection(r, 1, 1000)
	if err != nil || removed.Attack != base.Attack || removed.HP != base.HP || removed.MasteryRate != 0 || len(removed.Sources) != 1 {
		t.Fatal("source clear wrong", removed, err)
	}
	npc, err := e.WarMassNPC(1)
	if err != nil {
		t.Fatal(err)
	}
	sum := int64(0)
	for _, s := range npc {
		sum += s.Power
	}
	if len(npc) != 4 || sum != 100000 {
		t.Fatal("mass original npc", npc)
	}
	if path := os.Getenv("SHIGUANG_WAR_SOLDIER_FIXTURE"); path != "" {
		raw, _ := json.MarshalIndent(map[string]any{"soldiers": fixtures, "npc": npc, "trainLevel": 7, "tech": 438, "mastery": 101, "masteryLevel": 3}, "", "  ")
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func TestWarTrainingRealCostGatesAndNoOverallPowerShortcut(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 5006), true)
	r.Set(62041, 1)
	r.Set(Key(2021, 1), 101)
	r.Set(Key(51041, 1), 1)
	r.Set(62099, 9000000000000)
	if _, err = e.WarTraining(r, "trainLvUp", 1, false); !IsRefusal(err) {
		t.Fatal("overall power substituted", err)
	}
	r.Set(Key(55099, 1), 100000)
	if _, err = e.WarTraining(r, "trainLvUp", 1, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(51041, 1)) != 2 || Get(r, Key(37041, 1)) != 2000 || Get(r, Key(90041, 1)) != 0 {
		t.Fatal("carry level injected soldiers")
	}
	r.Set(Key(59041, 1), 1)
	cost := int64(0)
	for lv := int64(1); lv < 5; lv++ {
		n, er := e.CurveValue(cfg.Constants.N("WAR_SOLDIER_LV_UP_COST"), lv)
		if er != nil {
			t.Fatal(er)
		}
		cost += n
	}
	r.Set(Key(13005, 110365), cost)
	if _, err = e.WarTraining(r, "soldierLvUp", 1, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(59041, 1)) != 5 || Get(r, Key(13005, 110365)) != 0 {
		t.Fatal("actual cost/gate", cost, Get(r, Key(59041, 1)))
	}
	r.Set(Key(13005, 110365), 10000000)
	if _, err = e.WarTraining(r, "soldierLvUp", 1, false); !IsRefusal(err) {
		t.Fatal("total-level gate bypassed")
	}
	for _, kind := range []int64{2, 3, 4} {
		r.Set(Key(59041, kind), 5)
	}
	if _, err = e.WarTraining(r, "soldierLvUp", 1, false); err != nil {
		t.Fatal(err)
	}
}

func TestWarTrainingBootstrapNeverInventsSeasonTroopsOrUnlock(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.WarTrainingSync(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Attributes) != 0 {
		t.Fatal("locked bootstrap mutated")
	}
	r.Set(Key(2004, 5006), true)
	if err = e.WarTrainingSync(r); err != nil {
		t.Fatal(err)
	}
	for _, k := range []int64{1, 2, 3, 4} {
		if Get(r, Key(51041, k)) != 1 || Get(r, Key(37041, k)) != 1000 || Get(r, Key(90041, k)) != 0 || Get(r, Key(59041, k)) != 0 {
			t.Fatal("invalid basic initialization")
		}
	}
	if Get(r, 62041) != 0 || Get(r, 21041) != 0 || Get(r, 25041) != 0 {
		t.Fatal("invented war qualification")
	}
	r.Set(62041, 1)
	r.Set(Key(51041, 1), 2)
	r.Set(Key(59041, 1), 7)
	if err = e.WarTrainingSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(51041, 1)) != 2 || Get(r, Key(59041, 1)) != 7 || Get(r, Key(59041, 2)) != 1 {
		t.Fatal("relogin reset existing training")
	}
}
