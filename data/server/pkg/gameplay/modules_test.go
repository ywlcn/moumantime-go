package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestModuleUnlockCalendarConditionsAndReplay(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 16, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(3061, now.Add(-72*time.Hour-time.Second).Unix())
	r.Set(5001, 47) // Original level 47 reaches Trade's age 403 requirement.
	if e.ServerOpenDay(r) != 5 {
		t.Fatal("UTC+8 midnight did not advance the server day")
	}
	now = now.Add(-time.Second)
	if e.ServerOpenDay(r) != 4 {
		t.Fatal("UTC+8 midnight rollback did not reduce the server day")
	}
	// open_day<=30 is waived on a started private server; age unlock_con still applies.
	r.Set(5001, 1)
	if e.UnlockModule(r, 998) == nil || Get(r, Key(2004, 998)) != 0 {
		t.Fatal("age requirement bypassed")
	}
	r.Set(5001, 47)
	if err := e.UnlockModule(r, 998); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	stamp := Get(r, Key(4004, 998))
	now = now.Add(time.Hour)
	if err := e.UnlockModule(r, 998); err != nil || Get(r, Key(4004, 998)) != stamp {
		t.Fatal("repeated unlock changed the original unlock time", err)
	}
	if e.UnlockModule(r, -1) == nil {
		t.Fatal("unknown module accepted")
	}
	for _, start := range []int64{0, now.Add(time.Hour).Unix()} {
		r.Set(3061, start)
		if e.ServerOpenDay(r) != 0 || e.moduleDayReady(r, 168) {
			t.Fatal("missing or future server date bypassed the day gate")
		}
	}
	// A new unlocked trade level must open auto-sell via the normal Sync path.
	r.Set(3061, now.Add(-5*24*time.Hour).Unix())
	r.Set(Key(2004, 998), 0)
	r.Set(Key(3126, 1), 10002)
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(2004, 998)) != 1 || Get(r, Key(2004, 999)) != 1 {
		t.Fatal("day-gated trade or level-gated auto-sell did not unlock")
	}
}

func TestServerRoundConditionUsesAuthoritativeCalendar(t *testing.T) {
	now := time.Date(2026, 10, 22, 16, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	con := []any{int64(318), []any{}}
	for _, tc := range []struct{ day, first, later, want int64 }{
		{1, 7, 0, 1}, {7, 7, 0, 1}, {8, 7, 0, 0},
		{8, 7, 7, 2}, {13, 7, 7, 2}, {14, 7, 7, 3},
		{21, 7, 7, 4}, {1, 0, 7, 0}, {0, 7, 7, 0},
	} {
		r.Set(3061, now.Add(-time.Duration(tc.day-1)*24*time.Hour).Unix())
		r.Set(16061, tc.first)
		r.Set(17061, tc.later)
		got, err := e.Value(r, con)
		if tc.want == 0 {
			if err == nil {
				t.Fatalf("missing calendar accepted: %+v", tc)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("%+v: %d %v", tc, got, err)
		}
	}
}
