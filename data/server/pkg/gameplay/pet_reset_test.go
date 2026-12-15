package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestPetResetOriginalStageFloorAndPreview(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	if cfg.Get("PetEvolveStage", 0).N("reset_star") != 26 {
		t.Fatal("fixture stage changed")
	}
	for star := int64(0); star <= 26; star++ {
		r := &storage.Role{Attributes: map[string]any{}}
		for key, value := range map[int64]int64{Key(2004, 970): 1, Key(1071, 115001): 1, Key(2071, 115001): 2, Key(3071, 115001): star, Key(13005, 101000): 1000, Key(13005, 115001): 3} {
			r.Set(key, value)
		}
		a, err := e.ResetPet(r, 115001)
		if err != nil {
			t.Fatal(star, err)
		}
		if len(a.IDs) != 1 || a.IDs[0] != Key(13005, 110237) || a.Counts[0] != 25 {
			t.Fatalf("star %d: preview only refunds 25 food, got %+v", star, a)
		}
		if Get(r, Key(2071, 115001)) != 1 || Get(r, Key(3071, 115001)) != star || Get(r, Key(13005, 115001)) != 3 || Get(r, Key(13005, 101000)) != 800 {
			t.Fatal("reset changed protected stars/cards or wrong fee", star)
		}
		a, err = e.ResetPet(r, 115001)
		if err != nil || len(a.IDs) != 0 || Get(r, Key(13005, 101000)) != 800 || Get(r, Key(3071, 115001)) != star {
			t.Fatal("repeat reset charged/refunded or changed stars", star, err)
		}
	}
}
