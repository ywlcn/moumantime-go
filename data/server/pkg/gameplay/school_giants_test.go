package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestSchoolGiantLevelStepEffectsAndPower(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	id := int64(102006)
	for _, mod := range []int64{3101, 3105, 3110, 3113} {
		r.Set(Key(2004, mod), 1)
	}
	r.Set(Key(1022, id), 1)
	r.Set(Key(2022, id), 1)
	r.Set(Key(13112, id), 44000)
	base, err := e.combatGiant(r, id, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.DevelopSchoolGiant(r, "giantStepUp", id); err == nil {
		t.Fatal("incomplete step accepted")
	}
	for i := 0; i < 20; i++ {
		v, err := e.DevelopSchoolGiant(r, "giantLvUp", id)
		if err != nil {
			t.Fatal(err)
		}
		key := v.(int64)
		if key/10 != id || key%10 < 1 || key%10 > 4 {
			t.Fatal("client animation key", key)
		}
	}
	if Get(r, Key(13112, id)) != 4000 {
		t.Fatal("wrong level costs")
	}
	if _, err = e.DevelopSchoolGiant(r, "giantLvUp", id); err == nil {
		t.Fatal("full trends accepted level")
	}
	up, err := e.combatGiant(r, id, 1)
	if err != nil || up.Attack <= base.Attack || up.HP <= base.HP {
		t.Fatal("missing battle bonuses", base, up, err)
	}
	for index, want := range []int64{2500, 25000, 10, 10} {
		got, err := e.schoolTrendValue(r, id, index)
		if err != nil || got != want {
			t.Fatal("cumulative effects", index, got, err)
		}
	}
	if _, err = e.DevelopSchoolGiant(r, "giantStepUp", id); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(9112, id)) != 1 || Get(r, Key(13112, id)) != 0 {
		t.Fatal("step not persisted")
	}
	for i := 0; i < 4; i++ {
		if Get(r, Key(8112, id*10+int64(i)+1)) != 0 {
			t.Fatal("step levels not reset")
		}
	}
	if got, _ := e.schoolTrendValue(r, id, 0); got != 2500 {
		t.Fatal("step lost previous effects", got)
	}
	before, _ := e.schoolGiantPower(r)
	r.Set(Key(13112, id), 150000)
	if _, err = e.DevelopSchoolGiant(r, "giantLvUpOneKey", id); err != nil {
		t.Fatal(err)
	}
	after, _ := e.schoolGiantPower(r)
	if Get(r, Key(9112, id)) != 2 || Get(r, Key(13112, id)) != 0 || after <= before {
		t.Fatal("one-key cost/power", before, after)
	}
	if v, _ := e.schoolCapacity(r, id, 2); v != 20 {
		t.Fatal("management not cumulative", v)
	}
	if v, _ := e.schoolCapacity(r, id, 3); v != 20 {
		t.Fatal("leadership not cumulative", v)
	}
	r.Set(Key(9112, id), 99)
	r.Set(Key(13112, id), int64(9007199254740991))
	if _, err = e.DevelopSchoolGiant(r, "giantLvUpOneKey", id); err == nil {
		t.Fatal("max step accepted")
	}
}
