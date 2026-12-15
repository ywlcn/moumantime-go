package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"testing"
)

func fireGiantRole(t *testing.T, e *Engine) *storage.Role {
	t.Helper()
	r := treasureTestRole(e)
	r.Set(Key(2004, 6144), 1)
	r.Set(5001, 99)
	r.Set(Key(1022, 102029), 1)
	for i := 0; i < 100; i++ {
		if err := e.GrantTreasure(r, NewAward(), 136041, 1); err != nil {
			t.Fatal(err)
		}
		items, err := e.TreasureSnapshot(r)
		if err != nil {
			t.Fatal(err)
		}
		item := items[len(items)-1]
		if !e.treasureSupported(item) {
			continue
		}
		if _, err = e.TreasureWearEquipment(r, []TreasureWear{{item.ID, 102029}}); err != nil {
			t.Fatal(err)
		}
		if err = e.SetCombatTeam(r, []int64{1}, []int64{102029}); err != nil {
			t.Fatal(err)
		}
		return r
	}
	t.Fatal("no supported instance after bounded real draws")
	return nil
}

func TestFireArmourGiantRealProducerAndBattle(t *testing.T) {
	e := treasureTestEngine(t)
	r := fireGiantRole(t, e)
	if n, err := e.Value(r, []any{int64(326), []any{int64(1)}}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := e.FireArmourGiantLevelUp(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3166) != 1 || Get(r, 7166) != 1 {
		t.Fatal("missing current/permanent levels")
	}
	team := battle.Team{}
	if err := e.petTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if team.Bonuses[103] != 50 || team.Bonuses[104] != 50 {
		t.Fatal("actual team hook missing", team.Bonuses)
	}
	a := battle.Team{Attack: 10000, HP: 100000, MaxHP: 100000, Bonuses: team.Bonuses, Giants: []battle.Giant{{Tid: 102029, Slot: 1, Attack: 10000, HP: 100000, MaxHP: 100000}}}
	b := a
	b.Bonuses = nil
	result, err := battle.Run(e.Config, a, b, 13)
	if err != nil || result.Report == "" {
		t.Fatal("battle", err)
	}
	before, _ := json.Marshal(r)
	if err = e.FireArmourGiantLevelUp(r); !IsRefusal(err) {
		t.Fatal("unearned second level", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refused level changed state")
	}
	if _, err = e.TreasureTakeOff(r, 102029); err != nil {
		t.Fatal(err)
	}
	if err = e.FireArmourGiantRefresh(r); err != nil {
		t.Fatal(err)
	}
	team = battle.Team{}
	if err = e.petTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3166) != 1 || Get(r, 7166) != 0 || team.Bonuses[103] != 0 {
		t.Fatal("removed treasure retains resonance")
	}
}

func TestFireArmourGiantMismatchAndReload(t *testing.T) {
	e := treasureTestEngine(t)
	r := fireGiantRole(t, e)
	if err := e.FireArmourGiantLevelUp(r); err != nil {
		t.Fatal(err)
	}
	items, _ := e.TreasureSnapshot(r)
	var worn TreasureInfo
	for _, v := range items {
		if v.GiantID > 0 {
			worn = v
		}
	}
	r.Set(Key(1022, 102001), 1)
	if _, err := e.TreasureWearEquipment(r, []TreasureWear{{worn.ID, 102001}}); err != nil {
		t.Fatal(err)
	}
	if n, err := e.FireArmourGiantCount(r); err != nil || n != 0 {
		t.Fatal("wrong giant", n, err)
	}
	if _, err := e.TreasureWearEquipment(r, []TreasureWear{{worn.ID, 102029}}); err != nil {
		t.Fatal(err)
	}
	bytes, _ := json.Marshal(r)
	var copy storage.Role
	if err := json.Unmarshal(bytes, &copy); err != nil {
		t.Fatal(err)
	}
	if err := e.FireArmourGiantRefresh(&copy); err != nil {
		t.Fatal(err)
	}
	if Get(&copy, 3166) != 1 || Get(&copy, 7166) != 1 {
		t.Fatal("reopen lost levels")
	}
	r.Set(Key(1024, 1), 0)
	if err := e.FireArmourGiantRefresh(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 7166) != 0 {
		t.Fatal("bench retained bonus")
	}
}
