package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBatch17ChaosRankRewardsFrozenOwnership(t *testing.T) {
	e := teamPveTestEngine(t)
	begin, end, show := e.activityPeriod()
	now := begin + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	actor := &storage.Role{ID: 17, Account: "chaos-reward-owner", Attributes: map[string]any{}}
	actor.Set(Key(2004, 8022), 1)
	world := &storage.Role{ID: 999, Account: "chaos-reward-world", Attributes: map[string]any{}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(writePrivate(world, chaosExploreRankKey, &ChaosExploreRankBook{Period: begin, Rows: map[int64]ChaosExploreRankRow{17: {Player: 17, Score: 30, Account: actor.Account}}}))
	for _, tid := range []int64{2210, 2211, 2212} {
		if _, err := e.ChaosRankReward(world, actor, nil, tid, "getCommonRankReward"); !IsRefusal(err) {
			t.Fatal("early claim", tid, err)
		}
	}
	// Settlement fixture is the same frozen book emitted by the combat writer;
	// claiming must use frozen participants, not the actor's current guild.
	now = end + 1
	must(writePrivate(world, chaosFinalKey, &ChaosFinalBook{Period: begin, Guilds: []ChaosFinalRow{{ID: 42, Glory: 3000}}, Players: []ChaosFinalRow{{ID: 17, Player: 17, Glory: 3000}}}))
	must(writePrivate(world, chaosJourneyCityKey, &ChaosJourneyCityBook{Period: begin, Guilds: map[int64]*ChaosJourneyCityGuild{42: {ID: 42, Members: map[int64]string{17: actor.Account}}}}))
	actor.Set(1052, 9999)
	for _, tid := range []int64{2210, 2211, 2212} {
		v, err := e.ChaosRankReward(world, actor, nil, tid, "rankState")
		must(err)
		if v.(map[string]any)["myRank"] != int64(1) || v.(map[string]any)["reward"] != false {
			t.Fatal("state", tid, v)
		}
		before := map[int64]int64{}
		for _, p := range genericRankRewards(1) {
			before[p.Item] = Get(actor, Key(13005, p.Item))
		}
		v, err = e.ChaosRankReward(world, actor, nil, tid, "getCommonRankReward")
		must(err)
		if v.(map[string]any)["awardData"] == nil {
			t.Fatal("award envelope")
		}
		for _, p := range genericRankRewards(1) {
			if Get(actor, Key(13005, p.Item)) != before[p.Item]+p.Count {
				t.Fatal("award delta", p)
			}
		}
		raw, err := json.Marshal(actor)
		must(err)
		var reopened storage.Role
		must(json.Unmarshal(raw, &reopened))
		actor = &reopened
		if _, err = e.ChaosRankReward(world, actor, nil, tid, "getCommonRankReward"); !IsRefusal(err) {
			t.Fatal("duplicate", tid, err)
		}
	}
	late := &storage.Role{ID: 18, Account: "late", Attributes: map[string]any{}}
	late.Set(Key(2004, 8022), 1)
	late.Set(1052, 42)
	if _, err := e.ChaosRankReward(world, late, nil, 2211, "getCommonRankReward"); !IsRefusal(err) {
		t.Fatal("late guild join claim", err)
	}
	for _, raw := range chaosRankRewardConfig() {
		row := raw.(map[string]any)
		if row["rewards"] == "" {
			t.Fatal("empty tier")
		}
	}
	if len(chaosRankRewardConfig()) != 18 {
		t.Fatal("three six-tier rankings required")
	}
	now = show - 1
	if _, err := e.ChaosRankReward(world, actor, nil, 2210, "rankState"); err != nil {
		t.Fatal("claim-window state", err)
	}
}
