package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestWorldSettlementPeriodsAndRestart(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 123456, Attributes: map[string]any{}}
	// Day 13 -> 14 crosses the local fortnight, but not the Monday week.
	if err = e.worldSettle(r, 13); err != nil {
		t.Fatal(err)
	}
	for _, period := range []string{"daily", "weekly", "season"} {
		state(r)["world:participated:"+period] = 1
	}
	state(r)["world:score"] = 40
	before := Get(r, Key(13005, 101000))
	if err = e.worldSettle(r, 14); err != nil {
		t.Fatal(err)
	}
	if got := Get(r, Key(13005, 101000)) - before; got != worldDailyReward {
		t.Fatalf("daily and season settlement = %d", got)
	}
	if state(r)["world:score"] != 0 || state(r)["world:last-score"] != 40 {
		t.Fatal("season score did not roll over")
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	r = &restored
	// A long absence settles the one participated week, not every missed week.
	if err = e.worldSettle(r, 100); err != nil {
		t.Fatal(err)
	}
	want := before + worldDailyReward + worldWeeklyReward
	if Get(r, Key(13005, 101000)) != want {
		t.Fatal("offline rewards multiplied or lost")
	}
	for _, day := range []int64{100, 99, 101, 1000} {
		if err = e.worldSettle(r, day); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(13005, 101000)) != want {
			t.Fatal("settlement replay rewarded")
		}
	}
	values := map[string]string{}
	for _, raw := range e.LocalBackendConfigs() {
		v := raw.(map[string]any)
		values[v["key"].(string)] = v["value"].(string)
	}
	keys := []string{"CL_WORLD_CONFLICT_WEEKLY_AWARD_SUPREMACY"}
	for group := 1; group <= 6; group++ {
		keys = append(keys, fmt.Sprintf("CL_WORLD_CONFLICT_DAILY_AWARD_G%d", group), fmt.Sprintf("CL_WORLD_CONFLICT_WEEKLY_AWARD_G%d", group))
	}
	for _, key := range keys {
		if values[key] == "" {
			t.Fatalf("missing client reward config %s", key)
		}
	}
}

func TestWorldPromotionAndSupremeWeeklyReward(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.worldSettle(r, 0); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{2, 3, 4, 6} {
		state(r)["world:participated:season"] = 1
		state(r)["world:score"] = 10
		if err = e.worldSettle(r, int64(i+1)*14); err != nil {
			t.Fatal(err)
		}
		if worldGroup(r) != want || state(r)["world:last-rank"] != 1 {
			t.Fatalf("promotion %d: group=%d", i, worldGroup(r))
		}
	}
	if Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("season unexpectedly paid weekly reward")
	}
	state(r)["world:participated:weekly"] = 1
	if err = e.worldSettle(r, 63); err != nil {
		t.Fatal(err)
	}
	want := worldWeeklyReward + worldSeasonReward
	if Get(r, Key(13005, 101000)) != want {
		t.Fatal("supreme weekly reward missing")
	}
	if err = e.worldSettle(r, 63); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != want {
		t.Fatal("weekly reward repeated")
	}
	if err = e.worldSettle(r, 140); err != nil {
		t.Fatal(err)
	}
	if worldGroup(r) != 6 || state(r)["world:last-rank"] != 0 {
		t.Fatal("idle season invented rank or changed group")
	}
}
