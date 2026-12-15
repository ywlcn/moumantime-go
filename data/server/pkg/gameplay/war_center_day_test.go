package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWarCenterDaySevenDaysIndices(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 0, 0, 0, 0, time.FixedZone("server", 28800))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(71041, 2)
	for d := 0; d < 7; d++ {
		for _, idx := range []int64{0, 1} {
			r.Set(84041, idx)
			err = e.warCenterBattleDayCheck(r, 2353)
			allowed := idx == 0 || now.Weekday() == time.Saturday
			if (err == nil) != allowed {
				t.Fatal("wrong weekday gate", now, idx, err)
			}
			if err = e.warCenterBattleDayCheck(r, 2328); err != nil {
				t.Fatal("ordinary city gated", err)
			}
		}
		now = now.Add(24 * time.Hour)
	}
	r.Set(84041, 1)
	now = time.Date(2026, 10, 23, 15, 59, 59, 0, time.UTC)
	if e.warCenterBattleDayCheck(r, 2353) == nil {
		t.Fatal("Friday accepted")
	}
	now = now.Add(time.Second)
	if err = e.warCenterBattleDayCheck(r, 2353); err != nil {
		t.Fatal("server-zone Saturday rejected", err)
	}
	now = time.Date(2026, 10, 24, 15, 59, 59, 0, time.UTC)
	if err = e.warCenterBattleDayCheck(r, 2353); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	if e.warCenterBattleDayCheck(r, 2353) == nil {
		t.Fatal("Sunday accepted")
	}
	r.Set(84041, 9)
	if e.warCenterBattleDayCheck(r, 2353) == nil {
		t.Fatal("invalid schedule index accepted")
	}
}
