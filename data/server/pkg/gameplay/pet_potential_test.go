package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestPetPotentialAllLevelsAndEffects(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 970), 1)
	r.Set(Key(2004, 5901), 1)
	r.Set(Key(4004, 5901), e.Sec()-8*86400)
	totals := map[int64]int64{}
	maxima := map[int64]int64{}
	for _, row := range cfg.Tables["PetPotential"] {
		id := row.N("pet")
		totals[id] += row.N("cost_count")
		maxima[id] = max(maxima[id], row.N("lv"))
	}
	for id, exp := range totals {
		r.Set(Key(1071, id), 1)
		r.Set(Key(2071, id), 1)
		r.Set(Key(41071, id), exp)
	}
	out, err := e.AutoPetPotential(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["petList"].([]any)) != 17 {
		t.Fatal("missing configured pets")
	}
	var expectedPower int64
	for id, lv := range maxima {
		if Get(r, Key(40071, id)) != lv || Get(r, Key(41071, id)) != 0 {
			t.Fatal("potential cap/cost", id)
		}
		expectedPower += e.petPotential(id, lv).N("add_power")
	}
	power, err := e.petExtraPower(r)
	if err != nil || power != expectedPower {
		t.Fatal("potential power accumulated instead of current", power, expectedPower, err)
	}
	out, err = e.AutoPetPotential(r)
	if err != nil || len(out.(map[string]any)["petList"].([]any)) != 0 {
		t.Fatal("repeat bulk", err)
	}
	// Isolate every original effect category and its target giant.
	r = &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(1071, 115011), 1)
	r.Set(Key(2004, 970), 1)
	seen := map[int64]bool{}
	for _, row := range cfg.Tables["PetPotential"] {
		if row.N("pet") != 115011 {
			continue
		}
		effect := gameconfig.Number(row.A("effects")[0])
		if seen[effect] {
			continue
		}
		seen[effect] = true
		target := gameconfig.Number(row.A("giants")[0])
		r.Set(Key(40071, 115011), row.N("lv")-1)
		f0, a0, err := e.giantDevelopmentBonus(r, target, 0)
		if err != nil {
			t.Fatal(err)
		}
		h0, b0, err := e.giantDevelopmentBonus(r, target, 1)
		if err != nil {
			t.Fatal(err)
		}
		r.Set(Key(41071, 115011), row.N("cost_count"))
		if err = e.UpgradePetPotential(r, 115011); err != nil {
			t.Fatal(err)
		}
		f1, a1, err := e.giantDevelopmentBonus(r, target, 0)
		if err != nil {
			t.Fatal(err)
		}
		h1, b1, err := e.giantDevelopmentBonus(r, target, 1)
		if err != nil {
			t.Fatal(err)
		}
		prop := cfg.Get("Effect", effect).N("prop")
		if prop == 120 || prop == 125 {
			values, err := e.fireArmourProps(r, target)
			if err != nil {
				t.Fatal(err)
			}
			idx := 0
			if prop == 125 {
				idx = 1
			}
			if values[idx] <= 0 || f1 != f0 || h1 != h0 {
				t.Fatal("fire armour missing or double counted", effect, values)
			}
		} else if f1 == f0 && a1 == a0 && h1 == h0 && b1 == b0 {
			t.Fatal("paid potential without combat effect", effect)
		}
	}
	if len(seen) != 5 {
		t.Fatal("effect category coverage", seen)
	}
}
