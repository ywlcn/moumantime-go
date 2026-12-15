package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeasonCatalogClaimsScoreAndReload(t *testing.T) {
	e := ployTestEngine(t)
	start, end, _ := e.activityPeriod()
	now := start + 3600
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := &storage.Role{ID: 1, Account: "season-catalog", Attributes: map[string]any{}}
	r.Set(Key(2004, 8021), 1)
	r.Set(5001, 30)
	r.Set(2073, 25)
	r.Set(1325, 1)
	d, err := e.genericDefinition(r, 858)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Conditions) != 80 || len(d.Mall) != 2 {
		t.Fatal("missing season catalog")
	}
	p, err := e.activityProgress(r, 858)
	if err != nil {
		t.Fatal(err)
	}
	if p.Progress[20100] != 30 || p.Progress[20200] != 25 || p.Progress[21000] != 0 || p.Progress[22000] != 4000 {
		t.Fatalf("wrong authoritative progress %+v", p.Progress)
	}
	if _, err = e.GenericActivityClaim(r, 858, []int64{20105}, false); !IsRefusal(err) {
		t.Fatal("premature task", err)
	}
	if _, err = e.GenericActivityClaim(r, 858, []int64{20100, 20101}, false); err != nil {
		t.Fatal(err)
	}
	p, err = e.activityProgress(r, 858)
	if err != nil || p.Progress[21000] != 15 {
		t.Fatal("claimed task jade score", err, p.Progress[21000])
	}
	r.Set(Key(13005, 101000), 1000000)
	p, err = e.activityProgress(r, 858)
	if err != nil || p.Progress[21000] != 15 {
		t.Fatal("inventory inflated task score")
	}
	if _, err = e.GenericActivityClaim(r, 858, []int64{21000}, false); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityCommand(r, 858, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityCommand(r, 858, "getFundsAward", nil); err != nil {
		t.Fatal("fund claim included settlement-only conditions", err)
	}
	p, _ = e.activityProgress(r, 858)
	if !p.Claim[objectiveKey(23000, 1)] || p.Claim[objectiveKey(23000, 2)] {
		t.Fatal("paid tier mismatch")
	}
	if _, err = e.GenericActivityClaim(r, 858, []int64{24004}, false); !IsRefusal(err) {
		t.Fatal("early module settlement", err)
	}
	// The production observation point persists active eligibility before close.
	if err = saveActivityProgress(r, 858, p); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(before, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityClaim(&restored, 858, []int64{20100}, false); !IsRefusal(err) {
		t.Fatal("reloaded duplicate task", err)
	}
	now = end + 60
	restored.Set(5001, 100)
	if _, err = e.GenericActivityClaim(&restored, 858, []int64{24009}, false); !IsRefusal(err) {
		t.Fatal("post-end growth changed settlement", err)
	}
	if _, err = e.GenericActivityClaim(&restored, 858, []int64{24004}, false); err != nil {
		t.Fatal("frozen module tier", err)
	}
	if _, err = e.GenericActivityClaim(&restored, 858, []int64{24003}, false); !IsRefusal(err) {
		t.Fatal("lower tier also paid", err)
	}
	raw, _ := json.Marshal(&restored)
	json.Unmarshal(raw, r)
	if _, err = e.GenericActivityClaim(r, 858, []int64{24004}, false); !IsRefusal(err) {
		t.Fatal("duplicate settled reward", err)
	}
	now = start + 7*86400 + 60
	p, err = e.activityProgress(r, 858)
	if err != nil || len(p.Claim) != 0 || p.Tiers[1] || p.Progress[21000] != 0 {
		t.Fatal("cycle ledger leaked", err)
	}
	if p.Progress[22000] != 11000 {
		t.Fatal("current genuine standing not recomputed", p.Progress[22000])
	}
}

func TestSeasonCatalogNativeFixture(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{ID: 2, Account: "season-native", Attributes: map[string]any{}}
	r.Set(Key(2004, 8021), 1)
	r.Set(1325, 1)
	r.Set(5001, 50)
	r.Set(2073, 100)
	detail, err := e.GenericActivityDetail(r, 858)
	if err != nil {
		t.Fatal(err)
	}
	config := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	if len(config["conditionConfig"].([]any)) != 80 {
		t.Fatal("missing wire rows")
	}
	for _, v := range config["conditionConfig"].([]any) {
		row := v.(map[string]any)
		id, _ := activityNumber(row["conditionId"])
		if e.Config.Get("Condition", id) != nil {
			t.Fatal("local objective title shadowed by native table", id)
		}
	}
	for _, s := range seasonCatalog.Sources {
		if s.Kind == "attribute" && s.Attribute == 0 {
			t.Fatal("missing source")
		}
		if e.Config.Get("SeasonActivityScoreType", s.ScoreType) == nil || e.Config.Get("SeasonTaskGroup", s.Group) == nil {
			t.Fatal("unknown native mapping")
		}
	}
	if f := os.Getenv("SEASON_CATALOG_FIXTURE"); f != "" {
		b, _ := json.MarshalIndent(detail, "", "  ")
		if err = os.WriteFile(f, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
