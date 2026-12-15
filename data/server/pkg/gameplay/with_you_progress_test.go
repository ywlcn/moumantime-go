package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestWithYouSharedProgressReward(t *testing.T) {
	e, world, a, b := withYouFixture(t)
	call := func(actor, peer *storage.Role, op string, args gameconfig.Row) {
		t.Helper()
		if _, err := e.WithYou(world, actor, peer, op, args); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
	}
	call(a, nil, "firstEnter", nil)
	call(b, nil, "firstEnter", nil)
	call(a, nil, "invite", gameconfig.Row{"invitee": b.ID})
	call(b, a, "accept", gameconfig.Row{"inviter": a.ID})
	for i := 0; i < 9; i++ {
		call(a, b, "go", gameconfig.Row{"ten": false})
	}
	if _, err := e.GenericActivityClaim(a, WithYouActivityID, []int64{1}, false); !IsRefusal(err) {
		t.Fatalf("90 shared points must refuse reward: %v", err)
	}
	call(a, b, "go", gameconfig.Row{"ten": false})
	wire := map[string]any{}
	for _, role := range []*storage.Role{a, b} {
		p, err := e.activityProgress(role, WithYouActivityID)
		if err != nil || p.Progress[1] != 100 || Get(role, 11144) != 100 {
			t.Fatalf("both partners need authoritative condition progress: %+v %v", p, err)
		}
		// Reproduce an existing save produced before the fix. Login must repair it.
		p.Progress[1] = 0
		if err := saveActivityProgress(role, WithYouActivityID, p); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(role)
		reopened := &storage.Role{}
		if err := json.Unmarshal(raw, reopened); err != nil {
			t.Fatal(err)
		}
		if err := e.WithYouLoginProject(world, reopened); err != nil {
			t.Fatal(err)
		}
		p, _ = e.activityProgress(reopened, WithYouActivityID)
		config, data := e.genericConditions(reopened, withYouDefinition(), p)
		if p.Progress[1] != 100 || data[0].(map[string]any)["value"] != "100" {
			t.Fatal("login/detail failed to restore shared condition", p.Progress, data)
		}
		wire[role.Account] = map[string]any{"config": config, "before": data}
		before := Get(reopened, Key(13005, 101000))
		if _, err := e.GenericActivityClaim(reopened, WithYouActivityID, []int64{1}, false); err != nil {
			t.Fatal(err)
		}
		if Get(reopened, Key(13005, 101000)) != before+5 {
			t.Fatal("shared progress reward must grant exactly five jade")
		}
		if _, err := e.GenericActivityClaim(reopened, WithYouActivityID, []int64{1}, false); !IsRefusal(err) {
			t.Fatal("duplicate reward must refuse", err)
		}
		if Get(reopened, Key(13005, 101000)) != before+5 {
			t.Fatal("duplicate reward changed inventory")
		}
		p, _ = e.activityProgress(reopened, WithYouActivityID)
		_, data = e.genericConditions(reopened, withYouDefinition(), p)
		wire[role.Account].(map[string]any)["after"] = data
	}
	if out := os.Getenv("WITHYOU_PROGRESS_WIRE_OUT"); out != "" {
		raw, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
