package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestYanFireTaskCatalogKeepsReceipts(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 9994, Account: "yan-task", Attributes: map[string]any{}}
	r.Set(Key(2004, 5038), 1)
	d, err := e.genericDefinition(r, 813)
	if err != nil || len(d.Conditions) != 12 {
		t.Fatal("catalog missing", len(d.Conditions), err)
	}
	if d.Conditions[0].ID != 1 || d.Conditions[0].Normal[0][0].Count != 1 {
		t.Fatal("old rule changed")
	}
	p, err := e.activityProgress(r, 813)
	if err != nil {
		t.Fatal(err)
	}
	battle := &YanFireBattle{}
	yanFireRecordKills(battle, r.ID, 3)
	if err = e.yanFireFundProject(r, battle); err != nil {
		t.Fatal(err)
	}
	p, _ = e.activityProgress(r, 813)
	p.Tiers[1] = true
	p.Claim[objectiveKey(1, 0)] = true
	if err = saveActivityProgress(r, 813, p); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	r = &restored
	p, _ = e.activityProgress(r, 813)
	_, data := e.genericConditions(r, d, p)
	for _, raw := range data {
		row := raw.(map[string]any)
		if row["conditionId"] == int64(101) && row["value"] != "3" {
			t.Fatal("kill progress not projected after reload", row)
		}
	}
	if _, err = e.GenericActivityClaim(r, 813, []int64{101}, true); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(r, 813, []int64{102}, true); !IsRefusal(err) {
		t.Fatal("future kill tier")
	}
	if _, err = e.GenericActivityClaim(r, 813, []int64{101}, true); !IsRefusal(err) {
		t.Fatal("duplicate kill reward")
	}
	p, _ = e.activityProgress(r, 813)
	if !p.Claim[objectiveKey(1, 0)] || !p.Claim[objectiveKey(101, 1)] || p.Claim[objectiveKey(101, 2)] {
		t.Fatal("wrong layer receipt")
	}
	if _, err = e.GenericActivityCommand(r, 813, "clienttrigger", map[string]any{"progress": int64(1)}); !IsRefusal(err) {
		t.Fatal("client kill forgery")
	}
}
