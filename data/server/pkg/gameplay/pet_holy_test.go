package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func holyFixture(t *testing.T) (*Engine, *storage.Role) {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 970), 1)
	r.Set(Key(2004, 977), 1)
	if len(cfg.Tables["HolyPetStar"]) != 18 {
		t.Fatal("HolyPetStar not loaded")
	}
	return e, r
}

func TestHolyConstellationCostAwakenEffectsAndLimits(t *testing.T) {
	e, r := holyFixture(t)
	id := int64(115034)
	item := int64(170132)
	if e.UnlockHolyPet(r, id) == nil {
		t.Fatal("incomplete stars awakened")
	}
	r.Set(Key(13005, item), 100)
	for n := 0; n < 9; n++ {
		if err := e.UpgradeHolyPet(r, id); err != nil {
			t.Fatal(n, err)
		}
	}
	if Get(r, Key(13005, item)) != 0 || Get(r, Key(48071, id)) != 9 {
		t.Fatal("expected 8*10+20 material")
	}
	if e.UpgradeHolyPet(r, id) == nil {
		t.Fatal("upgraded past awakening gate")
	}
	if err := e.UnlockHolyPet(r, id); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if err := e.UnlockHolyPet(r, id); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("duplicate awakening changed state")
	}
	power, err := e.PetHolyPower(r)
	if err != nil || power != 20000000 {
		t.Fatal("holy base and constellation power", power, err)
	}
	r.Set(Key(13071, 1), id)
	linked, err := e.PetHolyPower(r)
	if err != nil || linked-power != 90000000 {
		t.Fatal("holy formation power", linked, power, err)
	}
	effects := map[int64]int64{}
	if err = e.PetHolyEffects(r, func(effect, arg, value int64) error { effects[effect] += value; return nil }); err != nil || effects[1013] == 0 || effects[1113] == 0 || effects[6008] == 0 {
		t.Fatal("constellation effects missing", effects, err)
	}
	team := &battle.Team{}
	if err = e.PetHolyTeam(r, team); err != nil || len(team.Pets) != 1 || len(team.Skills) != 3 || team.Skills[0].Tid != 13400 || team.Skills[0].Level != 1 {
		t.Fatal("holy battle skills", team, err)
	}
	r.Set(Key(13005, item), 100000)
	for n := 9; n < 99; n++ {
		if err = e.UpgradeHolyPet(r, id); err != nil {
			t.Fatal(n, err)
		}
	}
	before, _ = json.Marshal(r)
	if e.UpgradeHolyPet(r, id) == nil {
		t.Fatal("holy maximum bypassed")
	}
	after, _ = json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("maximum refusal mutated state")
	}
}

func TestHolyBindingResetAndPersistedRecovery(t *testing.T) {
	e, r := holyFixture(t)
	id := int64(115034)
	target := int64(115018)
	r.Set(Key(13005, 170132), 100)
	for n := 0; n < 9; n++ {
		if err := e.UpgradeHolyPet(r, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.UnlockHolyPet(r, id); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(1071, target), 1)
	r.Set(Key(2071, target), 1)
	if e.BindHolyPet(r, id, 115001) == nil {
		t.Fatal("unrelated follower accepted")
	}
	r.Set(Key(13071, 2), target)
	if e.BindHolyPet(r, id, target) == nil {
		t.Fatal("deployed follower accepted")
	}
	r.Set(Key(13071, 2), 0)
	if err := e.BindHolyPet(r, id, target); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13071, 1), id)
	if e.ValidatePetHolyFormation(r, target, 2) == nil {
		t.Fatal("holy and contracted follower deployed together")
	}
	r.Set(Key(32071, target*10+1), 1)
	r.Set(Key(36071, target), 1)
	r.Set(Key(33071, target), 1)
	team := &battle.Team{}
	if err := e.PetHolyTeam(r, team); err != nil || len(team.Skills) != 4 || team.Bonuses[103] <= 100 {
		t.Fatal("bound follower battle/skill missing", team, err)
	}
	r.Set(Key(13005, 110232), 10000)
	r.Set(Key(13005, 101000), 1000)
	if e.EvolveHolyPet(r, "evolve", id) == nil {
		t.Fatal("incomplete parts evolved")
	}
	for part := int64(1); part <= 4; part++ {
		if err := e.EvolveHolyPet(r, "rise", id*10+part); err != nil {
			t.Fatal(part, err)
		}
	}
	if err := e.EvolveHolyPet(r, "evolve", id); err != nil {
		t.Fatal(err)
	}
	materials := Get(r, Key(13005, 110232))
	if materials != 9650 {
		t.Fatal("holy rise/evolve cost", materials)
	}
	raw, _ := json.Marshal(r)
	rr := &storage.Role{}
	if err := json.Unmarshal(raw, rr); err != nil {
		t.Fatal(err)
	}
	award, err := e.ResetHolyPet(rr, id)
	if err != nil || len(award.IDs) != 1 || award.Counts[0] != 350 || Get(rr, Key(13005, 110232)) != 10000 || Get(rr, Key(13005, 101000)) != 500 {
		t.Fatal("holy reset refund/fee", award, err)
	}
	if Get(rr, Key(48071, id)) != 9 || Get(rr, Key(47071, id)) != target || Get(rr, Key(1071, id)) != 1 {
		t.Fatal("reset removed stars or binding")
	}
	award, err = e.ResetHolyPet(rr, id)
	if err != nil || len(award.IDs) != 0 || Get(rr, Key(13005, 101000)) != 500 {
		t.Fatal("duplicate reset charged/refunded", err)
	}
	if err = e.BindHolyPet(rr, id, 0); err != nil || Get(rr, Key(47071, id)) != 0 {
		t.Fatal("unbind", err)
	}
}
