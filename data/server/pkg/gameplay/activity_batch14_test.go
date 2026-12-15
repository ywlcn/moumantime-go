package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBatch14MilestonesRealProgressAndReload(t *testing.T) {
	e := ployTestEngine(t)
	for _, id := range []int64{838, 840} {
		d := activityDefinitionByID(id)
		if len(d.Conditions) < 12 {
			t.Fatal("short ladder", id)
		}
		for _, c := range d.Conditions {
			if c.ID < 200 {
				continue
			}
			r := &storage.Role{ID: 17, Account: "ladder-fixture", Attributes: map[string]any{}}
			r.Set(Key(2004, d.Unlock), 1)
			p, err := e.activityProgress(r, id)
			if err != nil {
				t.Fatal(err)
			}
			r.Set(c.Attribute, c.Target-1)
			if _, err = e.claimGenericActivity(r, d, p, []int64{c.ID}, true); err == nil {
				t.Fatal("premature", id, c.ID)
			}
			r.Set(c.Attribute, c.Target)
			if _, err = e.GenericActivityClaim(r, id, []int64{c.ID}, true); err != nil {
				t.Fatal(err)
			}
			p, err = e.activityProgress(r, id)
			if err != nil {
				t.Fatal(err)
			}
			if p.Claim[objectiveKey(c.ID, 1)] {
				t.Fatal("unpaid premium granted")
			}
			p.Tiers[1] = true
			p.Tiers[2] = true
			if err = saveActivityProgress(r, id, p); err != nil {
				t.Fatal(err)
			}
			if _, err = e.GenericActivityClaim(r, id, []int64{c.ID}, true); err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(r)
			var restored storage.Role
			if err = json.Unmarshal(raw, &restored); err != nil {
				t.Fatal(err)
			}
			p, err = e.activityProgress(&restored, id)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = e.claimGenericActivity(&restored, d, p, []int64{c.ID}, true); err == nil {
				t.Fatal("duplicate after reload")
			}
		}
	}
	start, _, _ := e.activityPeriod()
	d := anniversaryFundDefinition()
	for day := int64(1); day <= 6; day++ {
		e.Now = func() time.Time { return time.Unix(start+(day-1)*86400+60, 0) }
		r := &storage.Role{ID: 18, Account: "anniversary-fixture", Attributes: map[string]any{}}
		p, err := e.activityProgress(r, 808)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range d.Conditions {
			if c.Type == 16 && p.Progress[c.ID] != day {
				t.Fatal("server day missing", day, c.ID)
			}
		}
	}
}

func TestHuntingCatalogPreviewGrantAndHighStageReload(t *testing.T) {
	e := ployTestEngine(t)
	if len(huntingStages) != 12 {
		t.Fatal("stage ladder")
	}
	for _, stage := range []int64{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 1000} {
		r := &storage.Role{ID: 19, Account: "hunting-ladder", Attributes: map[string]any{}}
		r.Set(Key(2004, 5052), 1)
		s, err := e.huntingState(r)
		if err != nil {
			t.Fatal(err)
		}
		s.Stage = stage
		s.Eyes = map[int64]int64{0: 1000, 35: 1003}
		for i := int64(0); i < 36; i++ {
			if !huntingBig(i) {
				s.Indexed = append(s.Indexed, i)
			}
		}
		if err = e.saveHunting(r, s); err != nil {
			t.Fatal(err)
		}
		detail, err := e.GenericActivityDetail(r, 848)
		if err != nil {
			t.Fatal(err)
		}
		var unique struct {
			Stage []struct {
				FixRewards string `json:"fixRewards"`
			}
		}
		if err = json.Unmarshal([]byte(detail.(map[string]any)["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &unique); err != nil {
			t.Fatal(err)
		}
		rule := huntingStage(stage)
		prize, _ := activityPoolPrize("hunting.big", rule.BigIndex)
		if unique.Stage[rule.ID-1].FixRewards != activityPrizeString([]ActivityPrize{prize}, "|") {
			t.Fatal("preview mismatch")
		}
		if _, err = e.TreasureHunting(r, "pass", nil); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(13005, prize.Item)) != prize.Count {
			t.Fatal("wrong grant", stage)
		}
		raw, _ := json.Marshal(r)
		var restored storage.Role
		json.Unmarshal(raw, &restored)
		next, err := e.huntingState(&restored)
		if err != nil || next.Stage != stage+1 {
			t.Fatal("stage reset", next.Stage, err)
		}
		if _, err = e.TreasureHunting(&restored, "pass", nil); err == nil {
			t.Fatal("duplicate pass")
		}
	}
}
