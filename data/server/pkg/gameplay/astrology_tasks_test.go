package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func taskRole(t *testing.T, e *Engine) *storage.Role {
	t.Helper()
	r := treasureTestRole(e)
	for _, id := range []int64{5932, 5005, 6124, 5900} {
		r.Set(Key(2004, id), 1)
	}
	if _, err := e.AstrologyEnter(r); err != nil {
		t.Fatal(err)
	}
	return r
}
func taskStars(e *Engine, r *storage.Role, id int64) {
	for _, raw := range e.Config.Get("Astrology", id).A("giant") {
		g := gameconfig.Number(raw)
		r.Set(Key(1022, g), true)
		r.Set(Key(8022, g), 5)
	}
}
func TestAstrologyTaskActualProducersAndFailedDraw(t *testing.T) {
	e := treasureTestEngine(t)
	cases := []struct {
		name       string
		kind, item int64
		call       func(*storage.Role) error
	}{
		{"ploy", 356, 110134, func(r *storage.Role) error { _, err := e.PloyDraw(r, 1, false); return err }},
		{"house", 357, 163001, func(r *storage.Role) error { _, err := e.HouseDraw(r, 1, 163001, 1); return err }},
		{"book", 358, 110319, func(r *storage.Role) error { _, err := e.BookDraw(r, 1, 1, 110319); return err }},
		{"treasure", 359, 110221, func(r *storage.Role) error {
			_, err := e.TreasureDrawEquipment(r, "grub", 0, 1, false, false)
			return err
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := taskRole(t, e)
			if err := e.Grant(r, NewAward(), c.item, 1); err != nil {
				t.Fatal(err)
			}
			if err := c.call(r); err != nil {
				t.Fatal(err)
			}
			if Get(r, astrologyTaskKey(c.kind)) != 1 || Get(r, Key(13005, c.item)) != 0 {
				t.Fatal("committed producer did not count exactly once")
			}
			if err := c.call(r); !IsRefusal(err) {
				t.Fatal("unfunded draw accepted", err)
			}
			if Get(r, astrologyTaskKey(c.kind)) != 1 {
				t.Fatal("refusal counted")
			}
		})
	}
}
func TestAstrologyTaskUnlockQueueAndNoHistoricalBackfill(t *testing.T) {
	e := treasureTestEngine(t)
	r := taskRole(t, e)
	for _, key := range []int64{4122, 11300} {
		r.Set(key, 9000)
	}
	if err := e.AstrologyProject(r); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []int64{356, 357, 358, 359} {
		if Get(r, astrologyTaskKey(kind)) != 0 {
			t.Fatal("historical counter copied")
		}
	}
	for id, kind := range map[int64]int64{174011: 328, 174102: 356, 174103: 357, 174104: 358, 174105: 359} {
		taskStars(e, r, id)
		if kind == 328 {
			r.Set(6320, 99)
			if _, err := e.AstrologyDraw(r, 0, 1); err != nil {
				t.Fatal(err)
			}
		} else {
			r.Set(astrologyTaskKey(kind), 99)
			if err := e.astrologyTaskEvent(r, kind, 1); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.AstrologyProject(r); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(1320, id)) != 1 {
			t.Fatal("qualified task not unlocked", id)
		}
	}
	s, err := readAstrology(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Pending) != 6 {
		t.Fatal("pending queue", s.Pending)
	}
	before, _ := json.Marshal(s)
	if err = e.AstrologyProject(r); err != nil {
		t.Fatal(err)
	}
	s, _ = readAstrology(r)
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("duplicate task grant")
	}
	for _, id := range s.Pending {
		if err = e.AstrologyAcknowledge(r, []int64{id}); err != nil {
			t.Fatal(err)
		}
	}
	if err = e.AstrologyProject(r); err != nil {
		t.Fatal(err)
	}
	s, _ = readAstrology(r)
	if len(s.Pending) != 0 {
		t.Fatal("ack replayed tasks")
	}
	// Type69 astrology rows unlock ownership; unknown type69 stays blocked.
	if err = e.Grant(r, NewAward(), 174501, 1); err != nil || Get(r, Key(1320, 174501)) == 0 {
		t.Fatal("astrology star grant", err)
	}
	locked := &storage.Role{Attributes: map[string]any{}}
	if err = e.astrologyTaskEvent(locked, 356, 1); err != nil {
		t.Fatal(err)
	}
	if Get(locked, 16321) != 0 {
		t.Fatal("locked event counted")
	}
}
