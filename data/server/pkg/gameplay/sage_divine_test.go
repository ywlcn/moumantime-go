package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestSageDivineConfiguredCostsAndDrillEffects(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, tc := range []struct{ event, want int64 }{{11, 2}, {21, 3}, {22, 4}, {23, 5}, {24, 4}, {25, 6}} {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(Key(2004, 942), true)
		r.Set(6319, 10)
		r.Set(Key(13005, 110220), 200)
		if _, err = e.SageDivine(r, "happen", 10); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(13005, 110220)) != 0 || Get(r, 3319) != 10 {
			t.Fatal("configured ten cost")
		}
		// Deterministic test-only event deck; production uses a committed random shuffle.
		r.Set(2319, 2)
		if err = writePrivate(r, "sage:divine", &SageDivineDraw{Events: []int64{tc.event, 31, 31, 31, 11}, Opened: map[int64]bool{}}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SageDivine(r, "divine", 0); err != nil {
			t.Fatal(err)
		}
		key := int64(2319)
		if tc.event == 11 {
			key = 1319
		}
		if Get(r, key) != tc.want {
			t.Fatal("event effect", tc.event, Get(r, key), tc.want)
		}
		for i := int64(1); i < 4; i++ {
			if _, err = e.SageDivine(r, "divine", i); err != nil {
				t.Fatal(err)
			}
		}
		amount := int64(50)
		if tc.event == 11 {
			amount = 80
		}
		if Get(r, Key(13005, 173201)) != amount*Get(r, 2319)*10 || Get(r, 6319) != 20 {
			t.Fatal("ten result not multiplied")
		}
		if _, err = e.SageDivine(r, "happen", 1); !IsRefusal(err) {
			t.Fatal("insufficient resources accepted")
		}
	}
}
