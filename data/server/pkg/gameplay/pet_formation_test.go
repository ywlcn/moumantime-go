package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
	"testing"
)

func TestPetFormationEvolutionCombat(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	for _, mod := range []int64{970, 971, 977} {
		r.Set(Key(2004, mod), 1)
	}
	if err = e.Grant(r, NewAward(), 115018, 1); err != nil {
		t.Fatal(err)
	}
	if err = e.Grant(r, NewAward(), 115001, 1); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13005, 110232), 1000000)
	basePower, err := e.companionPower(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.LinkPet(r, 115018, 1); err != nil {
		t.Fatal(err)
	}
	power, err := e.companionPower(r)
	if err != nil || power-basePower != 600000 {
		t.Fatal("formation power", power-basePower, err)
	}
	for lv := int64(1); lv <= 6; lv++ {
		for part := int64(1); part <= 4; part++ {
			if err = e.EvolvePet(r, "rise", 1150180+part); err != nil {
				t.Fatal(lv, part, err)
			}
		}
	}
	if Get(r, Key(36071, 115018)) != 5 {
		t.Fatal("skill round not advanced")
	}
	if err = e.EvolvePet(r, "evolve", 115018); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(33071, 115018)) != 1 {
		t.Fatal("evolution not saved")
	}
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(2022, 102001), 100)
	linked, err := e.combatGiant(r, 102001, 1)
	if err != nil {
		t.Fatal(err)
	}
	team := battle.Team{Giants: []battle.Giant{linked}, HP: linked.HP, Attack: linked.Attack}
	if err = e.companionTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if len(team.Pets) != 1 || team.Pets[0] != 66 || len(team.Skills) < 1 || team.Bonuses[103] <= 0 {
		t.Fatal("pet battle inputs", team)
	}
	enemy := battle.Team{Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}, HP: 1000000000, Attack: 1}
	result, err := battle.RunRounds(cfg, team, enemy, 123, 2)
	if err != nil {
		t.Fatal(err)
	}
	var report battle.Report
	if err = json.Unmarshal([]byte(result.Report), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Fighters[0].Pets) != 1 || report.Fighters[0].Pets[0] != 66 || !strings.Contains(result.Report, "14001") {
		t.Fatal("pet skill/report absent", result.Report)
	}
	if err = e.LinkPet(r, 0, 1); err != nil {
		t.Fatal(err)
	}
	unlinked, err := e.combatGiant(r, 102001, 1)
	if err != nil || unlinked.Attack >= linked.Attack || unlinked.HP >= linked.HP {
		t.Fatal("unlink did not remove effects", linked, unlinked, err)
	}
	if err = e.LinkPet(r, 115018, 1); err != nil {
		t.Fatal(err)
	}
	if err = e.LinkPet(r, 115018, 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13071, 1)) != 0 || Get(r, Key(7071, 115018)) != 2 {
		t.Fatal("pet duplicated")
	}
	if err = e.LinkPet(r, 115001, 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(7071, 115018)) != 0 || Get(r, Key(7071, 115001)) != 2 {
		t.Fatal("replacement stale reverse map")
	}
	if err = e.LinkPet(r, 115001, 3); err == nil {
		t.Fatal("locked slot accepted")
	}
}
