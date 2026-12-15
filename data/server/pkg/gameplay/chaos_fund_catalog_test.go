package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestChaosFundRealProgressPrivilegesAndClaims(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Account: "chaos-fund", Attributes: map[string]any{}}
	r.Set(Key(2004, 8022), true)
	r.Set(1061, 1)
	r.Set(Key(13005, 101000), 10000)
	start, _, _ := e.activityPeriod()
	s := &ChaosJourneyExploreState{Period: start, Region: 1, Score: 3}
	if err = writePrivate(r, chaosJourneyStateKey, s); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ChaosFundClaim(r, 818, []int64{58003}, true); !IsRefusal(err) {
		t.Fatal("unearned", err)
	}
	if _, err = e.ChaosFundClaim(r, 818, []int64{58001}, true); err != nil {
		t.Fatal("free", err)
	}
	if _, err = e.ChaosFundClaim(r, 818, []int64{58001}, true); !IsRefusal(err) {
		t.Fatal("duplicate free", err)
	}
	before := Get(r, Key(13005, 101000))
	power, err := e.chaosTreasurePower(r, 1000)
	if err != nil || power != 1000 {
		t.Fatal(power, err)
	}
	beforeFundAttacks := Get(r, Key(13005, 176050))
	for _, mid := range []int64{41001, 41002} {
		args := map[string]any{"activityId": int64(818), "mallId": mid, "count": int64(1)}
		if _, err = e.ChaosFundCommand(r, 818, "buyMall", args); err != nil {
			t.Fatal(err)
		}
		if _, err = e.ChaosFundCommand(r, 818, "buyMall", args); !IsRefusal(err) {
			t.Fatal("repurchase", err)
		}
	}
	if Get(r, Key(13005, 101000)) != before-900 {
		t.Fatal("fund costs")
	}
	power, err = e.chaosTreasurePower(r, 1000)
	if err != nil || power != 2000 {
		t.Fatal("real power", power, err)
	}
	attacks := Get(r, Key(13005, 176050))
	if attacks != beforeFundAttacks+6 {
		t.Fatal("backfill", attacks)
	}
	if err = e.ChaosFundProject(r); err != nil || Get(r, Key(13005, 176050)) != attacks {
		t.Fatal("duplicate bonus", err)
	}
	if _, err = e.ChaosFundClaim(r, 818, []int64{58001, 58002}, true); err != nil {
		t.Fatal("paid+free", err)
	}
	if _, err = e.ChaosFundClaim(r, 818, []int64{58001, 58002}, true); !IsRefusal(err) {
		t.Fatal("duplicate paid", err)
	}
	blob, _ := json.Marshal(r)
	var reopened storage.Role
	if err = json.Unmarshal(blob, &reopened); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ChaosFundClaim(&reopened, 818, []int64{58001}, true); !IsRefusal(err) {
		t.Fatal("reopen claim", err)
	}
	detail, err := e.ChaosJourneyDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("CHAOS_FUND_WIRE"); path != "" {
		b, _ := json.Marshal(detail)
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	beforeDaily := Get(r, Key(13005, 176050))
	now = now.Add(24 * time.Hour)
	if err = e.ChaosFundProject(r); err != nil || Get(r, Key(13005, 176050)) != beforeDaily+2 {
		t.Fatal("next day", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	p, err := e.chaosFundState(r, 818)
	if err != nil || p.Tiers[1] || p.Progress[58001] != 0 {
		t.Fatal("period reset", err)
	}
}
