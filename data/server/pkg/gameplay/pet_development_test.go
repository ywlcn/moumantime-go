package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestPetDevelopmentCostsEffectsAndRecovery(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.Grant(r, NewAward(), 115001, 3); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13005, 110237), 100000)
	if err = e.PetDevelop(r, "levelUp", 115001, 1); err == nil {
		t.Fatal("locked pet module upgraded")
	}
	r.Set(Key(2004, 970), 1)
	before, _ := json.Marshal(r)
	if err = e.PetDevelop(r, "levelUp", 115001, 20); err == nil {
		t.Fatal("star gate bypassed")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("failed bulk level-up charged items")
	}
	flat0, rate0, err := e.giantDevelopmentBonus(r, 102004, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.PetDevelop(r, "levelUp", 115001, 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(2071, 115001)) != 3 || Get(r, Key(13005, 110237)) != 99925 {
		t.Fatal("level costs should be 25 + 50")
	}
	if err = e.PetDevelop(r, "starUp", 115001, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(3071, 115001)) != 1 || Get(r, Key(13005, 115001)) != 1 {
		t.Fatal("star card cost incorrect")
	}
	flat1, rate1, err := e.giantDevelopmentBonus(r, 102004, 0)
	if err != nil || flat1 <= flat0 || rate1 <= rate0 {
		t.Fatal("pet skills did not reach linked giant", flat0, flat1, rate0, rate1, err)
	}
	flatOther, rateOther, err := e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil || flatOther != 0 || rateOther != 0 {
		t.Fatal("pet bonuses leaked to unrelated giant", err)
	}
	power, err := e.companionPower(r)
	if err != nil || power != 60375 {
		t.Fatal("configured pet power", power, err)
	}
	raw, _ := json.Marshal(r)
	r = &storage.Role{}
	if err = json.Unmarshal(raw, r); err != nil {
		t.Fatal(err)
	}
	flat2, rate2, err := e.giantDevelopmentBonus(r, 102004, 0)
	if err != nil || flat2 != flat1 || rate2 != rate1 {
		t.Fatal("reload stacked/lost bonuses", err)
	}
	r.Set(Key(3071, 115001), 26)
	if err = e.PetDevelop(r, "starUp", 115001, 1); err == nil {
		t.Fatal("pet star maximum bypassed")
	}
}
