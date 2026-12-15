package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
)

func TestActivityCatalogMilestonesAndCache(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{ID: 17, Account: "catalog-milestone", Attributes: map[string]any{}}
	r.Set(Key(2004, 3005), 1)
	d, err := e.genericDefinition(r, 844)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Conditions) < 10 {
		t.Fatal("missing milestone ladder")
	}
	p, err := e.activityProgress(r, 844)
	if err != nil {
		t.Fatal(err)
	}
	c, err := objective(d, 120)
	if err != nil {
		t.Fatal(err)
	}
	p.Progress[1] = c.Target - 1
	if _, err = e.claimGenericActivity(r, d, p, []int64{c.ID}, false); err == nil {
		t.Fatal("premature claim")
	}
	p.Progress[1] = c.Target
	if _, err = e.claimGenericActivity(r, d, p, []int64{c.ID}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110065)) != 1 {
		t.Fatal("configured milestone bonus missing")
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	restoredProgress, err := e.activityProgress(&restored, 844)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.claimGenericActivity(&restored, d, restoredProgress, []int64{c.ID}, false); err == nil {
		t.Fatal("claim repeated after reload")
	}

	detail, err := e.GenericActivityDetail(r, 844)
	if err != nil {
		t.Fatal(err)
	}
	payload := detail.(map[string]any)
	config := payload["detailConfig"].(map[string]any)
	first := config["md5"]
	payload["mallBuyCountList"] = []any{map[string]any{"mallId": 1, "count": 1}}
	if err = stampActivityConfig(payload); err != nil {
		t.Fatal(err)
	}
	if first != config["md5"] {
		t.Fatal("progress changed static cache token")
	}
	config["uniqueConfig"] = "{\"draws\":[]}"
	if err = stampActivityConfig(payload); err != nil {
		t.Fatal(err)
	}
	if first == config["md5"] {
		t.Fatal("config change retained stale cache token")
	}
}

func TestActivityCatalogCopiesAndSources(t *testing.T) {
	definitions := genericActivityDefinitions()
	if len(definitions) != 95 {
		t.Fatal("base activity inventory changed; review catalog coverage", len(definitions))
	}
	milestones := 0
	for _, d := range definitions {
		seen := map[int64]bool{}
		for _, c := range d.Conditions {
			if seen[c.ID] {
				t.Fatalf("duplicate %d/%d", d.ID, c.ID)
			}
			seen[c.ID] = true
			if c.SourceID > 0 {
				// VoyageBuild owns this non-claimable aggregate counter; unlike
				// legacy milestone sources it is deliberately not a reward row.
				if d.ID == VoyageBuildActivityID && c.SourceID == 52000 {
					if c.Type != 52 || c.Client || c.ID < 52001 || c.ID > 52012 || c.Target <= 0 {
						t.Fatal("invalid authoritative voyage source", c)
					}
					milestones++
					continue
				}
				source, err := objective(d, c.SourceID)
				if err != nil || source.SourceID != 0 || c.Client || c.Target <= source.Target {
					t.Fatalf("invalid milestone source %d/%d", d.ID, c.ID)
				}
				milestones++
			}
		}
	}
	if milestones < 150 {
		t.Fatal("incomplete milestone catalog", milestones)
	}
	definitions[0].Conditions[0].Normal[0][0].Count = -1
	if genericActivityDefinitions()[0].Conditions[0].Normal[0][0].Count < 0 {
		t.Fatal("catalog copies alias")
	}
}
