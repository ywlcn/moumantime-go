package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampProgressTimestampStageBounds(t *testing.T) {
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	actor := &storage.Role{Attributes: map[string]any{}}
	actor.Set(Key(2004, 1034), true)
	for _, row := range []struct{ sec, stage int64 }{{start + 3599, 0}, {start + 3600, 1}, {start + 48*3600 - 1, 1}, {start + 48*3600, 2}, {start + 96*3600 - 1, 2}, {start + 96*3600, 3}, {start + 144*3600, 3}, {start + 168*3600 - 1, 3}} {
		now = time.Unix(row.sec, 0)
		for stage := int64(0); stage <= 4; stage++ {
			err := e.SixCampDisplayAck(actor, Key(6147, start*1000), stage)
			if (err == nil) != (row.stage > 0 && stage == row.stage) {
				t.Fatalf("stage boundary %+v input%d: %v", row, stage, err)
			}
		}
	}
	now = time.Unix(start+96*3600, 0)
	for _, id := range []int64{Key(6147, (start-86400)*1000), Key(6147, (start+86400)*1000), 6147, Key(10147, start*1000), Key(46147, 10000)} {
		if !IsRefusal(e.SixCampDisplayAck(actor, id, 3)) {
			t.Fatal("forged acknowledgement", id)
		}
	}
	actor.Set(Key(2004, 1034), false)
	if !IsRefusal(e.SixCampDisplayAck(actor, Key(6147, start*1000), 3)) {
		t.Fatal("locked display")
	}
}
