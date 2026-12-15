package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSpecialActivityExpandedCatalogGrants(t *testing.T) {
	e := teamPveTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC) }
	if len(specialActivities.GreatNation) != 12 || len(specialActivities.SkyAchievements) < 18 || len(specialActivities.SkyTreasure) < 10 {
		t.Fatal("incomplete special catalog")
	}
	grant := func(slots ActivitySlots) {
		t.Helper()
		r := &storage.Role{Attributes: map[string]any{}}
		if err := e.grantActivitySlots(r, NewAward(), slots, nil, 1); err != nil {
			t.Fatal("invalid configured reward", err)
		}
		for _, slot := range slots {
			if len(slot) != 1 || Get(r, Key(13005, slot[0].Item)) != slot[0].Count {
				t.Fatal("configured reward not delivered")
			}
		}
	}
	for _, rule := range specialActivities.GreatNation {
		grant(rule.Rewards)
	}
	for _, activity := range specialActivities.FreeAds {
		if len(activity.Tiers) != 3 {
			t.Fatal("native fixed free gift slots")
		}
		for _, rule := range activity.Tiers {
			grant(rule.Rewards)
		}
	}
	for _, id := range []int64{805, 816, 817} {
		if len(specialShopOffers(id)) != 10 {
			t.Fatal("expanded shop missing", id)
		}
		for _, offer := range specialShopOffers(id) {
			grant(offer.Rewards)
			r := &storage.Role{Attributes: map[string]any{}}
			r.Set(Key(2004, 5150), 1)
			r.Set(Key(2004, 8029), 1)
			r.Set(1061, 1)
			r.Set(Key(13005, offer.CostItem), offer.Cost)
			args := map[string]any{"activityId": id, "mallId": offer.ID, "count": int64(1)}
			var err error
			if id == 805 {
				_, err = e.SkyBattleShopBuy(r, args)
			} else if id == 816 {
				_, err = e.JoyLifeCivilShopBuy(r, args)
			} else {
				_, err = e.JoyLifeSkyShopBuy(r, args)
			}
			if err != nil {
				t.Fatal("expanded shop purchase", id, offer.ID, err)
			}
			for _, slot := range offer.Rewards {
				if Get(r, Key(13005, slot[0].Item)) != slot[0].Count {
					t.Fatal("shop delivered different reward")
				}
			}
			p, err := e.activityProgress(r, id)
			if err != nil || p.Buys[e.offerKey(offer)] != 1 {
				t.Fatal("shop purchase not recorded", err)
			}
		}
	}
	for _, prize := range specialActivities.SkyTreasure {
		grant(ActivitySlots{{{prize.Item, prize.Count}}})
	}
	for _, prize := range specialActivities.Bowl {
		grant(ActivitySlots{{{prize.Item, prize.Count}}})
	}
	for _, prize := range specialActivities.ChaosCaves {
		grant(ActivitySlots{{{prize.Item, prize.Count}}})
	}
	for _, prizes := range [][]ActivityPrize{specialActivities.ChaosCompose.Normal, specialActivities.ChaosCompose.Rare} {
		for _, prize := range prizes {
			grant(ActivitySlots{{prize}})
		}
	}
}

func TestGreatExpandedObjectiveDisplayEqualsAward(t *testing.T) {
	e := teamPveTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC) }
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 8019), 1)
	r.Set(2323, 2000)
	rules, data := e.greatConditions(r)
	if len(rules) != 84 || len(data) != 84 {
		t.Fatal("weekly expanded schedule")
	}
	id, _, _ := e.greatWeek()
	day := ((e.Sec()+28800)/86400+3)%7 + 1
	condition := day*100 + 12
	want := specialActivities.GreatNation[11]
	matched := false
	for _, raw := range rules {
		row := raw.(map[string]any)
		if row["conditionId"] == condition {
			matched = row["rewards"] == prizeString(want.Rewards) && row["param"].([]string)[0] == fmt.Sprint(want.Threshold)
		}
	}
	if !matched {
		t.Fatal("preview mismatch")
	}
	if _, err := e.ActivityClaim(r, id, []int64{condition}); err != nil {
		t.Fatal(err)
	}
	for _, slot := range want.Rewards {
		if Get(r, Key(13005, slot[0].Item)) != slot[0].Count {
			t.Fatal("grant mismatch")
		}
	}
	if _, err := e.ActivityClaim(r, id, []int64{condition}); !IsRefusal(err) {
		t.Fatal("repeated objective claim", err)
	}
}

func TestSpecialCompetitiveCatalogBoundsAndClaims(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 1034), 1)
	start, _, _ := e.activityPeriod()
	if err := writePrivate(r, "six-camp-peak:hunt", &SixCampPeakHunt{Period: start, Earned: 250000, Claimed: map[int64]bool{}}); err != nil {
		t.Fatal(err)
	}
	configs, _, err := e.SixCampPeakAchievementConditions(r)
	if err != nil || len(configs) != 9 {
		t.Fatal("expanded achievement conditions", err)
	}
	var ids []int64
	var want int64
	for i, reward := range sixCampMeritRewards {
		ids = append(ids, int64(12801+i))
		want += reward
	}
	if _, err = e.SixCampPeakAchievementClaim(r, ids); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != want {
		t.Fatal("expanded merit reward mismatch")
	}
	if _, err = e.SixCampPeakAchievementClaim(r, ids); !IsRefusal(err) {
		t.Fatal("expanded merit duplicate", err)
	}
	for key, tiers := range specialActivities.RankTiers {
		previous := int64(0)
		for _, tier := range tiers {
			if tier[0] != previous+1 || tier[1] < tier[0] || tier[2] <= 0 {
				t.Fatal("invalid rank catalog", key, tier)
			}
			if specialRankAmount(key, tier[0]) != tier[2] || specialRankAmount(key, tier[1]) != tier[2] {
				t.Fatal("rank boundary mismatch", key)
			}
			previous = tier[1]
		}
		if specialRankAmount(key, 0) != 0 || specialRankAmount(key, previous+1) != 0 {
			t.Fatal("rank outside eligibility", key)
		}
	}
	if len(specialActivities.Parameters["YanFire"]) < 40 || len(specialActivities.Parameters["SixCamp"]) < 40 || len(specialActivities.PetQuality) != 6 {
		t.Fatal("missing complete parameter tables")
	}
}

func TestChaosComposeExpandedCyclePreservesPity(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 8022), 1)
	for item := int64(176075); item <= 176080; item++ {
		r.Set(Key(13005, item), 50)
	}
	want := map[int64]int64{}
	for draw := int64(1); draw <= 50; draw++ {
		out, err := e.ChaosJourneyCompose(r, 818)
		if err != nil {
			t.Fatal(draw, err)
		}
		big := draw%specialActivities.ChaosCompose.Period == 0
		if out.(map[string]any)["bigReward"] != big || Get(r, 3326) != draw%10 {
			t.Fatal("pity changed", draw)
		}
		pool := specialActivities.ChaosCompose.Normal
		if big {
			pool = specialActivities.ChaosCompose.Rare
		}
		prize := pool[((draw-1)/10)%int64(len(pool))]
		want[prize.Item] += prize.Count
	}
	if len(want) < 5 {
		t.Fatal("expanded cycle did not visit distinct configured items")
	}
	for item, count := range want {
		if Get(r, Key(13005, item)) != count {
			t.Fatal("configured reward mismatch", item, count)
		}
	}
	if _, err := e.ChaosJourneyCompose(r, 818); !IsRefusal(err) {
		t.Fatal("exhausted fragments accepted", err)
	}
}
