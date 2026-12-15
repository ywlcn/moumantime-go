package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
)

func TestInvitationCatalogClaimAndReload(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{ID: 99, Account: "invite-catalog", Attributes: map[string]any{}}
	r.Set(Key(2004, 1005), 1)
	state(r)["invite:count"] = 150
	if len(invitationTiers) != 10 {
		t.Fatal("missing reward ladder")
	}
	if _, err := e.inviteClaim(r, []int64{1, 1}); !IsRefusal(err) {
		t.Fatal("duplicate request allowed")
	}
	if Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("invalid batch granted assets")
	}
	state(r)["invite:count"] = 149
	if _, err := e.inviteClaim(r, []int64{1, 10}); !IsRefusal(err) {
		t.Fatal("premature tier")
	}
	if Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("invalid batch partially granted")
	}
	state(r)["invite:count"] = 150
	ids := []int64{}
	totals := map[int64]int64{}
	for _, tier := range invitationTiers {
		ids = append(ids, tier.ID)
		for _, p := range tier.Rewards {
			totals[p.Item] += p.Count
		}
	}
	if _, err := e.inviteClaim(r, ids); err != nil {
		t.Fatal(err)
	}
	for item, count := range totals {
		if got := Get(r, Key(13005, item)); got != count {
			t.Fatalf("item %d got %d want %d", item, got, count)
		}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.inviteClaim(&restored, []int64{10}); !IsRefusal(err) {
		t.Fatal("repeat after reload")
	}
	detail := e.inviteDetail(&restored).(map[string]any)
	cc := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	configs := cc["conditionConfig"].([]any)
	for i, c := range configs {
		if c.(map[string]any)["rewards"] != invitationRewardString(invitationTiers[i].Rewards) {
			t.Fatal("preview mismatch")
		}
	}
	if dest := os.Getenv("SHIGUANG_INVITE_FIXTURE"); dest != "" {
		raw, err = json.Marshal([]any{detail})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(dest, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
