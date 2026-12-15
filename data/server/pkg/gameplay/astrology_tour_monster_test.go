package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func astroTourRole(t *testing.T, e *Engine) *storage.Role {
	r := taskRole(t, e)
	r.Set(Key(2004, 951), 1)
	row := e.Config.Tables["Tour"][0]
	r.Set(Key(3020, row.N("tid")), 1)
	return r
}
func astroTour(e *Engine, r *storage.Role, batch bool) error {
	row := e.Config.Tables["Tour"][0]
	_, err := e.Tour(r, e.Config.Get("Build", row.N("tid")).N("map"), batch)
	return err
}
func TestAstrologyTourActualBatchUnlockAndRefusal(t *testing.T) {
	e := treasureTestEngine(t)
	r := astroTourRole(t, e)
	taskStars(e, r, 174008)
	// Old generic history is not the new event count.
	r.Set(4066, 9000)
	if err := e.AstrologyProject(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 7321) != 0 || Get(r, Key(1320, 174008)) != 0 {
		t.Fatal("historical tour unlocked task")
	}
	if err := e.Grant(r, NewAward(), 101038, 2); err != nil {
		t.Fatal(err)
	}
	r.Set(7321, 28)
	if err := astroTour(e, r, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, 7321) != 30 || Get(r, Key(1320, 174008)) != 1 || Get(r, Key(13005, 101038)) != 0 {
		t.Fatal("batch did not count actual two tours")
	}
	if err := astroTour(e, r, false); !IsRefusal(err) {
		t.Fatal("no energy accepted", err)
	}
	if Get(r, 7321) != 30 {
		t.Fatal("refusal counted")
	}
}
func TestAstrologyMonsterActualFightUnlockAndDailyLimit(t *testing.T) {
	e := treasureTestEngine(t)
	r := taskRole(t, e)
	r.ID = 1919
	r.Account = "astrology-monster-isolated"
	r.Set(3061, e.Sec())
	r.Set(Key(2004, 2001), 1)
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(10022, 102001), 10000000)
	r.Set(Key(11022, 102001), 100000000)
	taskStars(e, r, 174006)
	r.Set(5321, 4)
	weekday := ((e.Sec()+28800)/86400+3)%7 + 1
	var tid int64
	for _, row := range e.Config.Tables["Monster"] {
		for _, day := range row.A("days") {
			if gameconfig.Number(day) == weekday {
				tid = row.N("tid")
			}
		}
	}
	if tid == 0 {
		t.Fatal("no actual monster")
	}
	if _, err := e.MonsterFight(r, tid); err != nil {
		t.Fatal(err)
	}
	if Get(r, 5321) != 5 || Get(r, Key(1320, 174006)) != 1 || Get(r, 5077) != 1 {
		t.Fatal("actual fight missing task")
	}
	r.Set(1077, e.Config.Constants.N("MONSTER_COUNT"))
	if _, err := e.MonsterFight(r, tid); !IsRefusal(err) {
		t.Fatal("daily cap accepted", err)
	}
	if Get(r, 5321) != 5 {
		t.Fatal("refusal counted")
	}
}
