package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestWithYouDirtyPreferencesCannotForgeProgress(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{ID: 1, Account: "settings", Attributes: map[string]any{}}
	r.Set(Key(2004, 5026), 1)
	if e.WithYouUISetting(r, Key(5144, 838), 1) == nil {
		t.Fatal("early ten")
	}
	r.Set(Key(7144, 838), 10)
	for _, id := range []int64{Key(5144, 838), Key(6144, 838), Key(8144, 838)} {
		if err := e.WithYouUISetting(r, id, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.WithYouUISetting(r, 9144, 838); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{11144, Key(5144, 999), Key(9144, 838), Key(7144, 838)} {
		if e.WithYouUISetting(r, id, 1) == nil {
			t.Fatal("forged state", id)
		}
	}
	if Get(r, Key(7144, 838)) != 10 || Get(r, 11144) != 0 {
		t.Fatal("authority mutated")
	}
}
