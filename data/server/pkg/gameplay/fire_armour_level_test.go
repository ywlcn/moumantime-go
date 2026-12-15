package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

// Fixture seeds only source materials/ownership, never derived fire/armour,
// book activation/star state, or saved fire/armour levels.
func fireLevelBooks(t *testing.T, e *Engine, r *storage.Role) {
	t.Helper()
	r.Set(5001, 99)
	r.Set(Key(2004, 5900), 1)
	giants := []int64{}
	seen := map[int64]bool{}
	for _, id := range []int64{148002, 148003} {
		row := e.Config.Get("Book", id)
		r.Set(Key(13005, row.N("piece")), 10000)
		if err := e.BookDevelop(r, "active", id, 1); err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 5; n++ {
			cost := e.bookCost("BookStarCost", "star", e.Config.Get("Item", id).N("quality"), int64(n))
			if !cost.B("self") {
				r.Set(Key(13005, cost.N("cost_item")), Get(r, Key(13005, cost.N("cost_item")))+cost.N("cost_count"))
			}
			if err := e.BookDevelop(r, "starUp", id, 1); err != nil {
				t.Fatal(err)
			}
		}
		for _, raw := range row.A("giants") {
			g := gameconfig.Number(raw)
			r.Set(Key(1022, g), 1)
			if !seen[g] {
				seen[g] = true
				giants = append(giants, g)
			}
		}
	}
	slots := []int64{}
	for i := range giants {
		slots = append(slots, int64(i+1))
	}
	if err := e.SetCombatTeam(r, slots, giants); err != nil {
		t.Fatal(err)
	}
}

func TestFireArmourLevelBooksPresetAndBattle(t *testing.T) {
	e := treasureTestEngine(t)
	r := treasureTestRole(e)
	fireLevelBooks(t, e, r)
	if err := e.FireArmourDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(86099, 102030)) != 600 || Get(r, Key(87099, 102030)) != 2400 {
		t.Fatal("actual book properties missing")
	}
	// Fire/armour no longer masquerade as flat attack/HP. Book's unrelated base
	// and attack-ratio effects remain intact.
	flat, _, err := e.giantDevelopmentBonus(r, 102030, 0)
	if err != nil || flat != 6000 {
		t.Fatal("old fire flat still present", flat, err)
	}
	for _, kind := range []int64{1001, 2001} {
		if lv, er := e.FireArmourLevelUp(r, kind); er != nil || lv != 2 {
			t.Fatal(lv, er)
		}
	}
	// Level 3 is the first row whose accuracy rank changes. It is a real
	// upgrade when the formation total pays for it, and a clean refusal when
	// it does not. Either way the saved level must stay on a configured row.
	fireLv := int64(2)
	before, _ := json.Marshal(r)
	lv, err := e.FireArmourLevelUp(r, 1001)
	if err != nil {
		after, _ := json.Marshal(r)
		if !IsRefusal(err) || string(before) != string(after) {
			t.Fatal("short fire total changed the role", err)
		}
	} else if lv != 3 {
		t.Fatal("fire level", lv)
	} else {
		fireLv = lv
	}
	a := battle.Team{Attack: 100000, HP: 1000000, MaxHP: 1000000}
	for n := int64(1); n <= 7; n++ {
		if id := Get(r, Key(1024, n)); id > 0 {
			a.Giants = append(a.Giants, battle.Giant{Tid: id, Slot: n})
		}
	}
	if err = e.FireArmourLevelTeam(r, &a); err != nil {
		t.Fatal(err)
	}
	if a.Bonuses[135] != 2 || a.Bonuses[136] != 2 || a.Bonuses[137] != 1 || a.Bonuses[138] != 1 {
		t.Fatal(a.Bonuses)
	}
	b := a
	b.Bonuses = nil
	boosted, err := battle.RunRounds(e.Config, a, b, 17, 1)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := battle.RunRounds(e.Config, b, b, 17, 1)
	if err != nil {
		t.Fatal(err)
	}
	if boosted.RemainingHP[1] >= plain.RemainingHP[1] {
		t.Fatal("ordinary battle did not apply firepower", boosted.RemainingHP, plain.RemainingHP)
	}
	if err = e.ToggleFormation(r, 2); err != nil {
		t.Fatal(err)
	}
	p, _ := e.FormationData(r)
	if p.Formations[0].FirePowerMaxLevel != fireLv || p.Formations[1].FirePowerMaxLevel != 0 {
		t.Fatal("preset levels leaked")
	}
	if _, err = e.FireArmourLevelUp(r, 1001); !IsRefusal(err) {
		t.Fatal("empty formation upgraded")
	}
	if err = e.ToggleFormation(r, 1); err != nil {
		t.Fatal(err)
	}
	p, _ = e.FormationData(r)
	if !p.Formations[0].Used || p.Formations[0].ArmourMaxLevel != 2 {
		t.Fatal("preset restoration")
	}
}

func TestFireArmourLevelPotentialProducer(t *testing.T) {
	e := treasureTestEngine(t)
	r := treasureTestRole(e)
	r.Set(Key(2004, 970), 1)
	r.Set(Key(1071, 115011), 1)
	// Sequential actual potential upgrades, with isolated source experience.
	for lv := int64(1); lv <= 11; lv++ {
		row := e.petPotential(115011, lv)
		r.Set(Key(41071, 115011), row.N("cost_count"))
		if err := e.UpgradePetPotential(r, 115011); err != nil {
			t.Fatal(err)
		}
	}
	v, err := e.fireArmourProps(r, 102005)
	if err != nil || v[0] != 20 {
		t.Fatal(v, err)
	}
	v, err = e.fireArmourProps(r, 102043)
	if err != nil || v[1] != 80 {
		t.Fatal(v, err)
	}
}
