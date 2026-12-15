package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestResonanceExperienceEffectsAndTeamHealth(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err := e.ClaimGiantResonance(r, []int64{102001}); err == nil {
		t.Fatal("locked accepted")
	}
	r.Set(Key(2004, 156), 1)
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(8022, 102001), 3)
	if err := e.ClaimGiantResonance(r, []int64{102001, 102001}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if err := e.ClaimGiantResonance(r, []int64{102001, 999999}); err == nil || Get(r, Key(3094, 102001)) != 0 {
		t.Fatal("partial validation mutated flags")
	}
	if err := e.ClaimGiantResonance(r, []int64{102001}); err != nil {
		t.Fatal(err)
	}
	if e.resonanceExp(r) != 8 || Get(r, 1094) != 3 {
		t.Fatal("incorrect claimed experience/level")
	}
	if err := e.ClaimGiantResonance(r, []int64{102001}); err != nil || e.resonanceExp(r) != 8 {
		t.Fatal("repeat duplicated experience")
	}
	team := battle.Team{Attack: 400, HP: 400, Giants: []battle.Giant{{HP: 100, MaxHP: 100}, {HP: 300, MaxHP: 300}}}
	if err := e.companionTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if team.Attack != 480 || team.HP != 1200 || team.Giants[0].MaxHP != 300 || team.Giants[1].MaxHP != 900 {
		t.Fatal("global bonus duplicated or not distributed", team)
	}
	for level := int64(1); level <= 3; level++ {
		if _, err := e.ClaimResonanceLevel(r); err != nil || Get(r, 2094) != level {
			t.Fatal("level reward", level, err)
		}
	}
	if _, err := e.ClaimResonanceLevel(r); err == nil {
		t.Fatal("unearned level rewarded")
	}
	_, rate, err := e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil || rate != 3 {
		t.Fatal("claimed level rate missing", rate, err)
	}
	power, err := e.companionPower(r)
	if err != nil || power != 18000 {
		t.Fatal("claimed power missing", power, err)
	}
	r.Set(Key(8022, 102001), 4)
	if err := e.ClaimGiantResonance(r, []int64{102001}); err != nil || e.resonanceExp(r) != 10 || Get(r, 1094) != 4 {
		t.Fatal("new star delta lost", err)
	}
}
