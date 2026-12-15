package battle

import (
	"encoding/json"
	"math/rand"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestTeamPveOptionalDamageRules(t *testing.T) {
	f := &fight{teamPve: true, rng: rand.New(rand.NewSource(1)), budget: 1000, cfg: &gameconfig.Catalog{}}
	f.f[0] = fighter{hp: 100000, team: Team{Attack: 10000, MaxHP: 100000}, mods: []modifier{{attr: 103, value: 100}, {attr: 137, value: 3}, {attr: 126, value: 50}}}
	f.f[1] = fighter{hp: 100000, team: Team{MaxHP: 100000}, mods: []modifier{{attr: 127, value: 200}}}
	if got := f.teamPveDamageRate(0, 103, 137); got != 130 {
		t.Fatal("137 correction", got)
	}
	if got := f.teamPveArmourDamage(0, 1, 10000); got != 8750 {
		t.Fatal("armour/firepower", got)
	}
	f.f[0].mods = append(f.f[0].mods, modifier{attr: 128, value: 1000})
	if got := f.teamPveArmourDamage(0, 1, 10000); got != 10500 {
		t.Fatal("piercing", got)
	}
	f.f[0].mods = append(f.f[0].mods, modifier{attr: 117, value: 1000}, modifier{attr: 118, value: 1000})
	f.f[1].mods = append(f.f[1].mods, modifier{attr: 134, value: 4})
	before := f.f[1].hp
	f.teamPveChongMing(0, 1, 1, 0)
	if delta := before - f.f[1].hp; delta != 7499 {
		t.Fatal("134 only extra hit", delta)
	}
	f.f[1].mods = append(f.f[1].mods, modifier{attr: 142, value: 1000})
	before = f.f[1].hp
	f.teamPveChongMing(0, 1, 1, 0)
	if f.f[1].hp != before {
		t.Fatal("chongming counter")
	}
	f.teamPve = false
	if f.teamPveDamageRate(0, 103, 137) != 100 || f.teamPveArmourDamage(0, 1, 10000) != 10000 {
		t.Fatal("other battle mode changed")
	}
}
func TestTeamPveStrategyIgnoreAndImmunity(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f := &fight{teamPve: true, rng: rand.New(rand.NewSource(1)), cfg: cfg}
	f.f[1].mods = []modifier{{attr: 155, value: 1000}}
	if !f.teamPveIgnoredStrategy(0, 20001) || len(f.report.Items) != 1 {
		t.Fatal("strategy not actually ignored")
	}
	if f.teamPveIgnoredStrategy(0, 1) {
		t.Fatal("ordinary attack identified as strategy")
	}
	f.f[0].mods = []modifier{{attr: 156, value: 1000}}
	if f.teamPveIgnoredStrategy(0, 20001) {
		t.Fatal("immunity ignored")
	}
	f.teamPve = false
	f.f[0].mods = nil
	if f.teamPveIgnoredStrategy(0, 20001) {
		t.Fatal("other mode changed")
	}
}

func TestTeamPveRulesRunActualReport(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	a := Team{HP: 100000, Attack: 1000, Giants: []Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}}
	b := a
	regular, err := Run(cfg, a, b, 2)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := RunTeamPve(cfg, a, b, 2)
	if err != nil {
		t.Fatal(err)
	}
	if regular.Report != plain.Report {
		t.Fatal("zero-rule baseline diverged")
	}
	damage := func(res Result) int64 {
		var report Report
		if err = json.Unmarshal([]byte(res.Report), &report); err != nil {
			t.Fatal(err)
		}
		var n int64
		for _, item := range report.Items {
			if at(item, 0) == 3 && at(item, 2) == 1 {
				n += at(item, 3)
			}
		}
		return n
	}
	b.Bonuses = map[int64]int64{127: 1000}
	armoured, err := RunTeamPve(cfg, a, b, 2)
	if err != nil {
		t.Fatal(err)
	}
	if damage(armoured) >= damage(plain) {
		t.Fatal("real report ignored armour")
	}
	cfg.Index["FightSkill"][20001] = gameconfig.Row{"tid": int64(20001), "type": int64(1), "probability": int64(1000), "effect_list": []any{int64(1)}}
	a.Skills = []ExtraSkill{{Tid: 20001, Level: 1}}
	b.Bonuses = map[int64]int64{155: 1000}
	ignored, err := RunTeamPve(cfg, a, b, 2)
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err = json.Unmarshal([]byte(ignored.Report), &report); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, item := range report.Items {
		if at(item, 0) == 1 && at(item, 3) == 50002 {
			count++
		}
		if at(item, 0) == 1 && at(item, 3) == 20001 {
			t.Fatal("ignored strategy still cast")
		}
	}
	if count == 0 {
		t.Fatal("real fight did not emit ignore skill")
	}
	a.Bonuses = map[int64]int64{156: 1000}
	immune, err := RunTeamPve(cfg, a, b, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(immune.Report), &report); err != nil {
		t.Fatal(err)
	}
	count = 0
	for _, item := range report.Items {
		if at(item, 0) == 1 && at(item, 3) == 20001 {
			count++
		}
		if at(item, 0) == 1 && at(item, 3) == 50002 {
			t.Fatal("immunity still ignored")
		}
	}
	if count == 0 {
		t.Fatal("immune strategy not cast")
	}
	if teamPveRatio(1000000000000000, 101000, 1) != 1000000000000000 {
		t.Fatal("ratio overflow bound")
	}
}

func TestTeamPveAttackBuffActualDamage(t *testing.T) {
	f := fixtureFight(t)
	f.teamPve = true
	f.f[0].mods = []modifier{{attr: 101, value: 1000}}
	f.f[1].hp = 1000
	f.budget = 20000
	f.effect(0, 1, 1, 0, 0)
	if f.f[1].hp != 800 {
		t.Fatal("101 attack modifier not consumed", f.f[1].hp)
	}
}
