package battle

import (
	"encoding/json"
	"math"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestInventHealingSpecialRatiosAndBounds(t *testing.T) {
	f := fixtureFight(t)
	f.f[0].hp = 100
	f.f[0].mods = []modifier{{attr: 116, value: 100}}
	f.budget = 20000
	heal := gameconfig.Row{"tid": int64(1), "type": int64(20), "value": []any{int64(100), int64(0)}}
	f.specialEffect(0, 0, heal, 1, 0, 0)
	if f.f[0].hp != 210 {
		t.Fatal("actual healing did not gain ten percent", f.f[0].hp)
	}
	f.f[0].hp = 100
	f.f[0].mods = []modifier{{attr: 116, value: -100}}
	f.specialEffect(0, 0, heal, 1, 0, 0)
	if f.f[0].hp != 190 {
		t.Fatal("actual opposing healing reduction missing", f.f[0].hp)
	}
	f.f[0].hp = 100
	f.f[0].mods = []modifier{{attr: 116, value: math.MinInt64}}
	f.specialEffect(0, 0, heal, 1, 0, 0)
	if f.f[0].hp != 110 {
		t.Fatal("healing negative lower bound", f.f[0].hp)
	}
	f.f[0].mods = []modifier{{attr: 159, value: 100}}
	f.f[1].mods = []modifier{{attr: 147, value: 100}}
	f.f[1].hp = 1000
	f.specialDamage(0, 1, 1, 100, 0)
	if f.f[1].hp != 901 {
		t.Fatal("special gain and reduction must both apply", f.f[1].hp)
	}
	f.f[0].mods = []modifier{{attr: 159, value: math.MinInt64}}
	f.f[1].mods = []modifier{{attr: 147, value: math.MinInt64}}
	f.f[1].hp = 1000
	f.specialDamage(0, 1, 1, 100, 0)
	if f.f[1].hp != 981 {
		t.Fatal("negative special ratio lower bounds", f.f[1].hp)
	}
	f.f[0].mods = []modifier{{attr: 159, value: 500}}
	f.f[1].mods = []modifier{{attr: 147, value: 500}}
	f.f[1].hp = 1000
	f.effect(0, 1, 1, 0, 0)
	if f.f[1].hp != 900 {
		t.Fatal("ordinary type2 damage changed", f.f[1].hp)
	}
	f.f[0].mods = []modifier{{attr: 159, value: math.MaxInt64}}
	f.f[1].mods = []modifier{{attr: 147, value: math.MinInt64}}
	f.f[1].hp = 1000
	f.specialDamage(0, 1, 1, math.MaxInt64, 0)
	if f.f[1].hp != 0 {
		t.Fatal("extreme special damage failed bounded kill")
	}
}

func TestInventEnemyBonusesChangeRealCombatSymmetrically(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic fixture skills isolate actual type7 damage and type3 healing.
	cfg.Index["FightSkill"][900001] = gameconfig.Row{"tid": int64(900001), "probability": int64(1000), "effect_list": []any{int64(900001), int64(900002)}}
	cfg.Index["FightEffect"][900001] = gameconfig.Row{"tid": int64(900001), "target": int64(2), "probability": []any{int64(1000), int64(0)}, "type": int64(7), "value": []any{int64(1000), int64(0)}}
	cfg.Index["FightEffect"][900002] = gameconfig.Row{"tid": int64(900002), "target": int64(1), "probability": []any{int64(1000), int64(0)}, "type": int64(3), "value": []any{int64(0), int64(0), int64(100), int64(0)}}
	team := func() Team {
		return Team{HP: 10000, Attack: 1000, Giants: []Giant{{Tid: 102001, Slot: 1, Skill: 900001, Level: 1}}}
	}
	a, b := team(), team()
	run := func(a, b Team) Result {
		t.Helper()
		r, er := RunRounds(cfg, a, b, 4, 10)
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	base := run(a, b)
	a.Bonuses = map[int64]int64{159: 500}
	a.EnemyBonuses = map[int64]int64{116: 500}
	better := run(a, b)
	opposite := run(b, a)
	if base.Report == better.Report || !better.Win || opposite.Win {
		t.Fatal("bonuses did not change real combat on both sides", base.Win, better.Win, opposite.Win)
	}
	// Isolate the actual configured healing suppression: positive-side buffs
	// stay constant; the enemy's emitted heal amount must fall.
	noSupp := a
	noSupp.EnemyBonuses = nil
	before, after := Report{}, Report{}
	if json.Unmarshal([]byte(run(noSupp, b).Report), &before) != nil || json.Unmarshal([]byte(better.Report), &after) != nil {
		t.Fatal("report decode")
	}
	sum := func(r Report) float64 {
		var n float64
		for _, row := range r.Items {
			if len(row) >= 4 && row[0] == float64(5) && row[2] == float64(1) {
				n += row[3].(float64)
			}
		}
		return n
	}
	if sum(after) >= sum(before) {
		t.Fatal("enemy heal events did not shrink", sum(before), sum(after))
	}
	for _, bad := range []map[int64]int64{{116: -1}, {116: 100001}, {116: math.MaxInt64}, {99: 10}} {
		a.EnemyBonuses = bad
		if _, er := Run(cfg, a, b, 1); er == nil {
			t.Fatal("invalid opposing ratio accepted", bad)
		}
	}
}
