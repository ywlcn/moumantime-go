package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifePowerFrozenRosterReadBoundary(t *testing.T) {
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	actor := &storage.Role{ID: 1, Attributes: map[string]any{"1061": int64(7)}}
	world := &storage.Role{ID: 99, Attributes: map[string]any{}}
	period, _, _ := e.activityPeriod()
	needed, err := e.JoyLifePowerNeedsRoster(world, actor)
	if err != nil || !needed {
		t.Fatal(needed, err)
	}
	if err = writePrivate(world, fmt.Sprintf("joy-life:power-settlement:%d", 7), &JoyLifePowerSettlement{Period: period}); err != nil {
		t.Fatal(err)
	}
	needed, err = e.JoyLifePowerNeedsRoster(world, actor)
	if err != nil || needed {
		t.Fatal("frozen roster reread", needed, err)
	}
	now = now.Add(7 * 24 * time.Hour)
	needed, err = e.JoyLifePowerNeedsRoster(world, actor)
	if err != nil || !needed {
		t.Fatal("new period skipped", needed, err)
	}
}
