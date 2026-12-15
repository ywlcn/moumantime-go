package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJourneyTasksDailyRealActionsReloadAndDayChange(t *testing.T) {
	e, w, a, b := withYouFixture(t)
	call := func(r, p *storage.Role, op string, args gameconfig.Row) {
		t.Helper()
		if _, err := e.WithYou(w, r, p, op, args); err != nil {
			t.Fatal(op, err)
		}
	}
	call(a, nil, "firstEnter", nil)
	call(b, nil, "firstEnter", nil)
	call(a, nil, "invite", gameconfig.Row{"invitee": b.ID})
	call(b, a, "accept", gameconfig.Row{"inviter": a.ID})
	if _, err := e.GenericActivityClaim(a, 838, []int64{3000}, false); !IsRefusal(err) {
		t.Fatal("zero travel must refuse", err)
	}
	for i := 0; i < 5; i++ {
		call(a, b, "go", gameconfig.Row{"ten": false})
	}
	p, _ := e.activityProgress(a, 838)
	if p.Progress[3002] != 5 || p.Progress[3008] != 0 {
		t.Fatal(p.Progress)
	}
	peer, _ := e.activityProgress(b, 838)
	if peer.Progress[3000] != 0 {
		t.Fatal("partner must not receive other's daily action")
	}
	call(a, b, "claimSerendipity", gameconfig.Row{"size": int64(1)})
	if _, err := e.GenericActivityClaim(a, 838, []int64{3000, 3001, 3002, 3008}, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(a)
	var reopened storage.Role
	if err := json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	a = &reopened
	if _, err := e.GenericActivityClaim(a, 838, []int64{3000}, false); !IsRefusal(err) {
		t.Fatal("reload duplicate", err)
	}
	p, _ = e.activityProgress(a, 838)
	if p.Progress[3008] != 1 {
		t.Fatal("adventure counter lost")
	}
	old := e.Now()
	e.Now = func() time.Time { return old.Add(24 * time.Hour) }
	// Detail reads initialize today's ledger but must not strand yesterday's claim flags.
	if _, err := e.GenericActivityDetail(a, 838); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityClaim(a, 838, []int64{3000}, false); !IsRefusal(err) {
		t.Fatal("new day needs new action", err)
	}
	call(a, b, "go", gameconfig.Row{"ten": false})
	if _, err := e.GenericActivityClaim(a, 838, []int64{3000}, false); err != nil {
		t.Fatal("new day claim", err)
	}
	p, _ = e.activityProgress(a, 838)
	if p.Progress[1] != 60 || p.Progress[3000] != 1 {
		t.Fatal("daily reset affected cumulative", p.Progress)
	}
}

func TestJourneyTasksNativeWireAndLegacyBusiness(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(start+3600, 0) }
	wire := map[int64]any{}
	for _, id := range []int64{838, 865, 867, 855} {
		d := activityDefinitionByID(id)
		r := &storage.Role{ID: id, Account: "journey", Attributes: map[string]any{}}
		r.Set(Key(2004, d.Unlock), 1)
		for _, task := range journeyTaskRows(id) {
			for _, slots := range append([]ActivitySlots{task.Normal}, task.Paid...) {
				for _, slot := range slots {
					for _, prize := range slot {
						if e.Config.Get("Item", prize.Item) == nil {
							t.Fatal("missing reward", prize)
						}
					}
				}
			}
		}
		if id == 865 {
			if err := writePrivate(r, "evergrande:local-business:865", evergrandeBusiness{Begin: start, Welcome: 20}); err != nil {
				t.Fatal(err)
			}
			p, _ := e.activityProgress(r, id)
			if p.Progress[3104] != 20 {
				t.Fatal("legacy business not projected", p.Progress)
			}
			if _, err := e.GenericActivityClaim(r, id, []int64{3104}, false); err != nil {
				t.Fatal(err)
			}
		}
		var detail any
		var err error
		if id == 867 {
			detail, err = e.TeamWestLandLocalDetail(r)
		} else {
			detail, err = e.GenericActivityDetail(r, id)
		}
		if err != nil {
			t.Fatal(err)
		}
		wire[id] = detail
		cc := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
		rows := cc["conditionConfig"].([]any)
		want := 12
		if id == 838 {
			want = 25
		}
		if id == 867 {
			want = 24
		}
		if id == 855 {
			want = 21
		}
		if len(rows) != want {
			t.Fatal(id, "count", len(rows), want)
		}
	}
	if path := os.Getenv("JOURNEY_TASK_WIRE_OUT"); path != "" {
		raw, _ := json.Marshal(wire)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
