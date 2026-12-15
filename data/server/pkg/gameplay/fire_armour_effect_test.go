package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"testing"
)

func TestFireArmourEffectRealSpecialAndBattle(t *testing.T) {
	e := treasureTestEngine(t)
	r := treasureTestRole(e)
	r.Set(5001, 99)
	// Explicit kernel fixture; cfg556 does not naturally unlock module 6145.
	r.Set(Key(2004, 6145), 1)
	r.Set(Key(1022, 102029), 1)
	found := false
	for i := 0; i < 150; i++ {
		if err := e.GrantTreasure(r, NewAward(), 136041, 1); err != nil {
			t.Fatal(err)
		}
		items, _ := e.TreasureSnapshot(r)
		item := items[len(items)-1]
		for _, p := range item.SpecialEffectMap {
			if p.SpecialEffectID == 350 {
				found = true
			}
		}
		if !found {
			continue
		}
		if _, err := e.TreasureWearEquipment(r, []TreasureWear{{item.ID, 102029}}); err != nil {
			t.Fatal(err)
		}
		break
	}
	if !found {
		t.Fatal("bounded real producer did not yield special")
	}
	if err := e.SetCombatTeam(r, []int64{1}, []int64{102029}); err != nil {
		t.Fatal(err)
	}
	if n, err := e.FireArmourEffectCount(r); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	r.Set(Key(2004, 6145), 0)
	lockedBefore, _ := json.Marshal(r)
	if err := e.FireArmourEffectLevelUp(r); !IsRefusal(err) {
		t.Fatal("closed module accepted", err)
	}
	lockedAfter, _ := json.Marshal(r)
	if string(lockedBefore) != string(lockedAfter) {
		t.Fatal("closed module mutated role")
	}
	r.Set(Key(2004, 6145), 1)
	if err := e.FireArmourEffectLevelUp(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 4166) != 1 || Get(r, 8166) != 1 {
		t.Fatal("missing levels")
	}
	a := battle.Team{Attack: 10000, HP: 100000, MaxHP: 100000, Giants: []battle.Giant{{Tid: 102029, Slot: 1, Attack: 10000, HP: 100000, MaxHP: 100000}}}
	if err := e.petTeam(r, &a); err != nil {
		t.Fatal(err)
	}
	if a.Bonuses[111] != 10 || a.Bonuses[112] != 10 || len(a.Giants[0].ExtraEffects) != 1 || a.Giants[0].ExtraEffects[0].EffectTid != 50040 {
		t.Fatal(a)
	}
	// Same deterministic battle isolates the actual effect; do not equate a
	// populated wire field with combat implementation.
	a.Bonuses = nil
	b := a
	b.Bonuses = nil
	b.Giants = append([]battle.Giant(nil), a.Giants...)
	b.Giants[0].ExtraEffects = nil
	enhanced, err := battle.RunRounds(e.Config, a, b, 13, 1)
	if err != nil {
		t.Fatal(err)
	}
	base, err := battle.RunRounds(e.Config, b, b, 13, 1)
	if err != nil {
		t.Fatal(err)
	}
	if enhanced.RemainingHP[1] >= base.RemainingHP[1] {
		t.Fatal("special did not improve combat", enhanced.RemainingHP, base.RemainingHP)
	}
	var report battle.Report
	if err = json.Unmarshal([]byte(enhanced.Report), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Fighters[0].Giants[0].ExtraEffects) != 1 {
		t.Fatal("replay dropped special")
	}
	before, _ := json.Marshal(r)
	if err = e.FireArmourEffectLevelUp(r); !IsRefusal(err) {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal mutated role")
	}
	if _, err = e.TreasureTakeOff(r, 102029); err != nil {
		t.Fatal(err)
	}
	if err = e.FireArmourEffectRefresh(r); err != nil {
		t.Fatal(err)
	}
	a.Bonuses = nil
	if err = e.petTeam(r, &a); err != nil {
		t.Fatal(err)
	}
	if Get(r, 4166) != 1 || Get(r, 8166) != 0 || len(a.Giants[0].ExtraEffects) != 0 || a.Bonuses[111] != 0 {
		t.Fatal("takeoff retained effect")
	}
	// Unsupported effects still refuse at the authoritative battle boundary.
	b.Giants[0].ExtraEffects = []battle.ExtraEffect{{EffectTid: 50050, Lv: 1}}
	if _, err = battle.Run(e.Config, b, a, 13); err == nil {
		t.Fatal("unsupported special accepted")
	}
}
