package gameplay

import (
	"testing"
	"time"

	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func TestFirstRechargePackBuyAndDailyClaim(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 1005), 1)
	r.Set(Key(1023, 103000), 1)
	if err = e.Grant(r, NewAward(), 101035, 100); err != nil {
		t.Fatal(err)
	}
	mains := e.ActivityMain(r)
	found := false
	for _, raw := range mains {
		row := raw.(map[string]any)
		if row["activityId"] == FirstRechargeActivityID && row["type"] == int64(107) {
			found = true
		}
	}
	if !found {
		t.Fatal("first recharge missing from activity list")
	}
	detail, err := e.ActivityDetail(r, FirstRechargeActivityID)
	if err != nil {
		t.Fatal(err)
	}
	config := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	malls := config["mallConfig"].([]any)
	if len(malls) != 3 {
		t.Fatal("pack count", len(malls))
	}
	award, err := e.purchaseFirstRecharge(r, 1)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1022, 102010)) != 1 || Get(r, Key(13005, 101035)) != 94 || Get(r, 5015) != 1 {
		t.Fatal("purchase result", Get(r, Key(1022, 102010)), Get(r, Key(13005, 101035)), Get(r, 5015), award)
	}
	if _, err = e.purchaseFirstRecharge(r, 1); err == nil {
		t.Fatal("repeat purchase accepted")
	}
	if _, err = e.firstRechargeClaim(r, []int64{101}); err == nil {
		t.Fatal("day one claimed twice")
	}
	if _, err = e.firstRechargeClaim(r, []int64{102}); err == nil {
		t.Fatal("future day claimed")
	}
	now = now.Add(24 * time.Hour)
	claimed, err := e.firstRechargeClaim(r, []int64{102})
	if err != nil || Get(r, Key(13005, 101000)) < 300 {
		t.Fatal("day two", err, claimed, Get(r, Key(13005, 101000)))
	}
	award, err = e.purchaseFirstRecharge(r, 2)
	if err != nil || Get(r, Key(1023, 103001)) != 1 || Get(r, 5015) != 2 {
		t.Fatal("mate pack", err, award, Get(r, Key(1023, 103001)), Get(r, 5015))
	}
}
