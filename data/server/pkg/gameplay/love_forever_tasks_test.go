package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLoveForeverDailyTasksActualGiftAttendanceReload(t *testing.T) {
	e, w, rs := loveFixture(t)
	a, b := rs[0], rs[1]
	call := func(r, p *storage.Role, op string, args gameconfig.Row) {
		t.Helper()
		if _, err := e.LoveForever(w, r, p, op, args); err != nil {
			t.Fatal(op, err)
		}
	}
	if _, err := e.GenericActivityClaim(a, 855, []int64{3400}, false); !IsRefusal(err) {
		t.Fatal("unearned claim", err)
	}
	call(a, b, "sendGift", gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157003), "giftNum": int64(3)})
	p, _ := e.activityProgress(a, 855)
	if p.Progress[3400] != 3 || p.Progress[3406] != 0 {
		t.Fatal(p.Progress)
	}
	p, _ = e.activityProgress(b, 855)
	if p.Progress[3400] != 0 {
		t.Fatal("recipient counted as sender")
	}
	s, _ := e.loveWorld(w)
	for id := range s.Shows {
		call(a, nil, "joinShow", gameconfig.Row{"showId": id, "attendAll": false})
	}
	p, _ = e.activityProgress(a, 855)
	if p.Progress[3406] != 3 || Get(a, 3182) != 3 {
		t.Fatal("actual attendance", p.Progress)
	}
	if _, err := e.GenericActivityClaim(a, 855, []int64{3400, 3401, 3406, 3407, 3408, 1}, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(a)
	var opened storage.Role
	json.Unmarshal(raw, &opened)
	a = &opened
	if _, err := e.GenericActivityClaim(a, 855, []int64{3400}, false); !IsRefusal(err) {
		t.Fatal("duplicate after reload", err)
	}
	now := e.Now()
	e.Now = func() time.Time { return now.Add(24 * time.Hour) }
	if _, err := e.GenericActivityDetail(a, 855); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityClaim(a, 855, []int64{3400}, false); !IsRefusal(err) {
		t.Fatal("new day needs action", err)
	}
	call(a, b, "sendGift", gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157001), "giftNum": int64(1)})
	if _, err := e.GenericActivityClaim(a, 855, []int64{3400}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityClaim(a, 855, []int64{1}, false); !IsRefusal(err) {
		t.Fatal("daily reset cleared old cumulative claim", err)
	}
	p, _ = e.activityProgress(a, 855)
	if p.Progress[3400] != 1 || p.Progress[3406] != 0 || Get(a, 3182) != 3 {
		t.Fatal("daily/cumulative isolation", p.Progress)
	}
}
