package gameplay

import (
	"encoding/json"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestPetSuitAllLevelsEffectsPowerAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, suit := range cfg.Tables["PetSuit"] {
		id := suit.N("tid")
		r := &storage.Role{Attributes: map[string]any{}}
		if !IsRefusal(e.ActivatePetSuit(r, id)) {
			t.Fatal("locked suit")
		}
		r.Set(Key(2004, 970), 1)
		if !IsRefusal(e.ActivatePetSuit(r, id)) {
			t.Fatal("missing members")
		}
		for _, raw := range suit.A("pets") {
			pet := gameconfig.Number(raw)
			r.Set(Key(1071, pet), 1)
			r.Set(Key(2071, pet), 1)
		}
		for i, raw := range suit.A("star") {
			star := gameconfig.Number(raw)
			if i > 0 && !IsRefusal(e.ActivatePetSuit(r, id)) {
				t.Fatal("star gate", id, i)
			}
			for _, p := range suit.A("pets") {
				r.Set(Key(3071, gameconfig.Number(p)), star)
			}
			if err := e.ActivatePetSuit(r, id); err != nil {
				t.Fatal(id, i, err)
			}
			lv := int64(i + 1)
			if Get(r, Key(4071, id)) != lv {
				t.Fatal("level")
			}
			// Isolate suit effects from its member pet bonuses.
			x := &storage.Role{Attributes: map[string]any{}}
			x.Set(Key(4071, id), lv)
			power, err := e.companionPower(x)
			if err != nil {
				t.Fatal(err)
			}
			want, err := e.CurveValue(suit.N("level_power"), lv)
			if err != nil || power != want {
				t.Fatal("suit power", id, power, want, err)
			}
			skill := cfg.Get("Skill", suit.N("skill"))
			value, err := e.SkillValue(suit.N("skill"), lv)
			if err != nil {
				t.Fatal(err)
			}
			if skill.N("effect") == 6008 {
				if e.godhoodBattleBonuses(x)[skill.N("effect_arg")] != value {
					t.Fatal("global battle bonus", id)
				}
			} else {
				for _, g := range cfg.Tables["Giant"] {
					gid := g.N("tid")
					x.Set(Key(2022, gid), 100)
					base := &storage.Role{Attributes: map[string]any{}}
					base.Set(Key(2022, gid), 100)
					before, err := e.combatGiant(base, gid, 1)
					if err != nil {
						t.Fatal(err)
					}
					after, err := e.combatGiant(x, gid, 1)
					if err != nil {
						t.Fatal(err)
					}
					match := cfg.Get("Effect", skill.N("effect")).N("code_range") == 111 || g.N("soldier_type") == skill.N("effect_arg")
					if match {
						old, next := before.Attack, after.Attack
						if cfg.Get("Effect", skill.N("effect")).N("prop") == 105 {
							old, next = before.HP, after.HP
						}
						if next <= old || math.Abs(float64(next)-float64(old)*(1+float64(value)/1000)) > 2 {
							t.Fatal("suit battle scaling", id, gid, old, next)
						}
					} else if after.Attack != before.Attack || after.HP != before.HP {
						t.Fatal("wrong soldier type boosted", id, gid)
					}
				}
			}
			blob, _ := json.Marshal(x)
			var reopened storage.Role
			if json.Unmarshal(blob, &reopened) != nil {
				t.Fatal("decode")
			}
			got, err := e.companionPower(&reopened)
			if err != nil || got != power {
				t.Fatal("reload duplicates power", err)
			}
		}
		if !IsRefusal(e.ActivatePetSuit(r, id)) {
			t.Fatal("beyond max")
		}
	}
}
