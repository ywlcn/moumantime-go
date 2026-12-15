package battle

import (
	"encoding/json"
	"math/rand"
	"os"
	"shiguang/pkg/gameconfig"
	"testing"
)

func fixtureFight(t *testing.T) *fight {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f := &fight{cfg: cfg, rng: rand.New(rand.NewSource(4)), round: 1, budget: 20000}
	for i := 0; i < 2; i++ {
		f.f[i] = fighter{hp: 1000, team: Team{HP: 1000, MaxHP: 1000, Attack: 100, Giants: []Giant{{Tid: 102001, Slot: 1}}}}
	}
	return f
}

func TestConfiguredSkillTermination(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range cfg.Tables["FightSkill"] {
		probability := skill["probability"]
		skill["probability"] = int64(1000)
		team := Team{HP: 2000, Attack: 1000, Giants: []Giant{{Tid: 102001, Slot: 1, Skin: 10200101, Skill: skill.N("tid"), Level: 1, HP: 2000, MaxHP: 2000}}}
		opponent := team
		opponent.Giants = []Giant{{Tid: 102002, Slot: 1, Skin: 10200201, Skill: 1, Level: 1, HP: 2000, MaxHP: 2000}}
		result, e := Run(cfg, team, opponent, 7)
		skill["probability"] = probability
		if e != nil {
			t.Fatalf("skill %d: %v", skill.N("tid"), e)
		}
		if result.Round > 50 || len(result.Report) > 2000000 {
			t.Fatalf("skill %d exceeded report budget", skill.N("tid"))
		}
		if skill.N("tid") == 100 {
			if path := os.Getenv("SHIGUANG_TRIGGER_REPORT_PATH"); path != "" {
				data, e := json.Marshal(result)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(path, data, 0600); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
}
func TestTriggeredDotExpiryAndDispel(t *testing.T) {
	f := fixtureFight(t)
	f.addBuff(0, 1, 1101, 1, 0)
	if f.f[0].hp != 1000 || f.f[0].shield != 0 {
		t.Fatal("DOT ran on attachment or became a shield")
	}
	f.emit(0, 3, 0)
	if f.f[0].hp != 950 {
		t.Fatalf("expected 50 DOT, got HP %d", f.f[0].hp)
	}
	f.addBuff(0, 0, 201, 1, 0)
	if f.attr(0, 103) != 100 {
		t.Fatal("damage buff absent")
	}
	for _, b := range f.f[0].buffs {
		if b.tid == 201 {
			f.removeBuff(b)
		}
	}
	if f.attr(0, 103) != 0 {
		t.Fatal("dispel kept modifier")
	}
	f.round = 3
	f.expireBuffs()
	before := f.f[0].hp
	f.emit(0, 3, 0)
	if f.f[0].hp != before {
		t.Fatal("expired DOT triggered")
	}
}
func TestPreventDeathAndCooldown(t *testing.T) {
	f := fixtureFight(t)
	f.addBuff(0, 0, 2701, 1, 0)
	f.damage(0, 1, 2000, 0)
	if f.f[0].hp != 1 {
		t.Fatal("death prevention failed")
	}
	f.damage(0, 1, 2000, 0)
	if f.f[0].hp != 0 {
		t.Fatal("death prevention repeated")
	}
	f = fixtureFight(t)
	f.cfg.Index["FightBuff"][999001] = gameconfig.Row{"trigger": int64(3), "trigger_cd": int64(2), "trigger_count": int64(2), "round": int64(10), "effect_list": []any{int64(1)}}
	f.addBuff(0, 0, 999001, 1, 0)
	f.emit(0, 3, 0)
	f.emit(0, 3, 0)
	if f.f[1].hp != 900 {
		t.Fatal("cooldown not enforced")
	}
	f.round = 3
	f.emit(0, 3, 0)
	f.round = 5
	f.emit(0, 3, 0)
	if f.f[1].hp != 800 {
		t.Fatal("trigger limit not enforced")
	}
}
func TestControlStateAndRecursiveTriggerBound(t *testing.T) {
	f := fixtureFight(t)
	f.addBuff(0, 1, 2201, 1, 0)
	if !f.hasState(0, 2) {
		t.Fatal("control state absent")
	}
	f.expireBuffs()
	if f.hasState(0, 2) {
		t.Fatal("control state did not expire")
	}
	f = fixtureFight(t)
	f.cfg.Index["FightBuff"][999002] = gameconfig.Row{"trigger": int64(6), "round": int64(10), "effect_list": []any{int64(1)}}
	f.addBuff(0, 0, 999002, 1, 0)
	f.addBuff(1, 1, 999002, 1, 0)
	f.damage(0, 1, 100, 0)
	if f.budget < 19900 || f.f[0].hp != 800 || f.f[1].hp != 900 {
		t.Fatalf("recursive reactions unbounded or wrong: budget %d HP %d/%d", f.budget, f.f[0].hp, f.f[1].hp)
	}
}

func TestActualTriggeredSkillChain(t *testing.T) {
	f := fixtureFight(t)
	// Actual rows: buff 4112 -> StartRound -> effect273 -> skill6401 -> effect274.
	f.addBuff(0, 0, 4112, 1, 0)
	f.emit(0, 1, 0)
	if f.f[1].hp != 900 {
		t.Fatalf("triggered skill chain did not deal 100 damage: %d", f.f[1].hp)
	}
}

func TestConfiguredShieldUsesMaximumHealth(t *testing.T) {
	f := fixtureFight(t)
	f.effect(0, 164, 1, 0, 0)
	if f.f[0].shield != 200 {
		t.Fatalf("shield should use 20%% of 1000 maximum HP: %d", f.f[0].shield)
	}
	f.damage(0, 1, 250, 0)
	if f.f[0].hp != 950 || f.f[0].shield != 0 {
		t.Fatalf("shield absorption incorrect: HP %d shield %d", f.f[0].hp, f.f[0].shield)
	}
}
