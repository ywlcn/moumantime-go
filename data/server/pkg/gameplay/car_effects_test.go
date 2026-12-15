package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestCarImprovementEffectsAndPowerSurviveReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 164), 1)
	r.Set(4098, 1)
	r.Set(Key(13005, 116007), 3)
	if err = e.Car(r, "unlockCar", 6); err != nil {
		t.Fatal(err)
	}
	_, before, err := e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Car(r, "carImprove", 6); err != nil {
		t.Fatal(err)
	}
	_, after, err := e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil || after-before != 20 {
		t.Fatalf("improvement did not apply configured skill: %d %d %v", before, after, err)
	}
	power, err := e.companionPower(r)
	if err != nil || power != 501000 {
		t.Fatal("car power missing", power, err)
	}
	raw, _ := json.Marshal(r)
	r = &storage.Role{}
	if err = json.Unmarshal(raw, r); err != nil {
		t.Fatal(err)
	}
	_, restored, err := e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil || restored != after {
		t.Fatal("reload stacked/lost improvement", err)
	}
	if err = e.Car(r, "carImprove", 6); err != nil {
		t.Fatal(err)
	}
	_, second, err := e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil || second-after != 20 {
		t.Fatal("second improvement not linear", err)
	}
	if err = e.Car(r, "carImprove", 6); err == nil {
		t.Fatal("free improvement without materials")
	}
	team := battle.Team{}
	if err = e.companionTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if team.CarTid != 6 || len(team.Skills) != 1 || !team.Skills[0].Passive || team.Skills[0].Tid != 110000 {
		t.Fatal("car passive was not attached")
	}
	if err = e.MainlineDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 97099) != 50 {
		t.Fatal("car leadership attribute missing")
	}
}
