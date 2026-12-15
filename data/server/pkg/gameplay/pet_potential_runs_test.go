package gameplay

import (
	"errors"
	"reflect"
	"testing"

	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func linearPetPotentialEffects(e *Engine, r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, row := range e.Config.Tables["PetPotential"] {
		id := row.N("pet")
		if Get(r, Key(1071, id)) == 0 || Get(r, Key(40071, id)) < row.N("lv") {
			continue
		}
		if len(row.A("effects")) != len(row.A("effect_values")) {
			return Deny("invalid pet potential effects")
		}
		for _, giant := range row.A("giants") {
			for i, raw := range row.A("effects") {
				if err := apply(gameconfig.Number(raw), gameconfig.Number(giant), gameconfig.Number(row.A("effect_values")[i])); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func TestPetPotentialRunsMatchOriginal(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for mode := 0; mode < 3; mode++ {
		r := &storage.Role{Attributes: map[string]any{}}
		for _, row := range cfg.Tables["PetPotential"] {
			id := row.N("pet")
			if mode == 2 || (mode == 1 && id%2 == 0) {
				r.Set(Key(1071, id), 1)
				r.Set(Key(40071, id), 1000000)
			}
		}
		for _, stop := range []int{0, 3} {
			var want, got [][3]int64
			halt := errors.New("callback stop")
			collect := func(dst *[][3]int64) func(int64, int64, int64) error {
				return func(a, b, c int64) error {
					*dst = append(*dst, [3]int64{a, b, c})
					if stop > 0 && len(*dst) == stop {
						return halt
					}
					return nil
				}
			}
			err1 := linearPetPotentialEffects(e, r, collect(&want))
			err2 := e.petPotentialEffects(r, collect(&got))
			if !reflect.DeepEqual(want, got) || err1 != err2 {
				t.Fatalf("mode=%d stop=%d effects/order/error changed", mode, stop)
			}
		}
	}
}

func BenchmarkPetPotentialUnowned(b *testing.B) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		b.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	apply := func(int64, int64, int64) error { return nil }
	b.Run("linear", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := linearPetPotentialEffects(e, r, apply); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("runs", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := e.petPotentialEffects(r, apply); err != nil {
				b.Fatal(err)
			}
		}
	})
}
