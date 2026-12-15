package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type SixCampAchievements struct {
	Period  int64
	Claimed map[int64]bool
}

var sixCampMeritThresholds = func() []int64 {
	out := []int64{}
	for _, tier := range sixCampCatalog.MeritTiers {
		out = append(out, tier.Threshold)
	}
	return out
}()
var sixCampMeritRewards = func() []int64 {
	out := []int64{}
	for _, tier := range sixCampCatalog.MeritTiers {
		out = append(out, tier.Rewards[0].Count)
	}
	return out
}()

func (e *Engine) sixCampAchievements(actor *storage.Role) (*SixCampAchievements, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampAchievements](actor, "six-camp:achievements")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampAchievements{Period: start, Claimed: map[int64]bool{}}
	}
	return v, nil
}

// The original type-126 counter is shared by achievement and hunting panels.
// Thresholds/rewards are a bounded local policy; merit is earned by actual play.
func (e *Engine) SixCampAchievementConditions(actor *storage.Role) ([]any, []any, error) {
	if _, err := e.sixCampHuntState(actor); err != nil {
		return nil, nil, err
	}
	st, err := e.sixCampAchievements(actor)
	if err != nil {
		return nil, nil, err
	}
	value := Get(actor, Key(16063, 8121260))
	configs, data := []any{}, []any{}
	for hero := int64(1); hero <= 3; hero++ {
		for i, threshold := range sixCampMeritThresholds {
			tier := int64(i + 1)
			id := int64(12600) + hero*10 + tier
			configs = append(configs, map[string]any{"activityId": 812, "conditionId": id, "type": 126, "title": "军功成就", "desc": "累计获得{0}军功", "param": []string{fmt.Sprint(threshold), "0"}, "rewards": sixCampCatalogRewards(sixCampCatalog.MeritTiers[i].Rewards), "masterRewards": "", "extendParam": fmt.Sprint(hero), "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
			data = append(data, map[string]any{"conditionId": id, "value": fmt.Sprint(value), "getReward": st.Claimed[tier], "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
		}
	}
	return configs, data, nil
}

func (e *Engine) SixCampAchievementClaim(actor *storage.Role, ids []int64) (*Award, error) {
	if Get(actor, Key(2004, 1034)) == 0 || len(ids) == 0 || len(ids) > len(sixCampMeritThresholds) {
		return nil, Deny("six camp achievement unavailable")
	}
	if _, err := e.sixCampHuntState(actor); err != nil {
		return nil, err
	}
	st, err := e.sixCampAchievements(actor)
	if err != nil {
		return nil, err
	}
	score := Get(actor, Key(16063, 8121260))
	seen := map[int64]bool{}
	for _, id := range ids {
		encoded := id - 12600
		hero, tier := encoded/10, encoded%10
		if hero < 1 || hero > 3 || tier < 1 || tier > int64(len(sixCampMeritThresholds)) || seen[tier] || st.Claimed[tier] || score < sixCampMeritThresholds[tier-1] {
			return nil, Deny("six camp achievement incomplete or claimed")
		}
		seen[tier] = true
	}
	award := NewAward()
	for _, id := range ids {
		tier := (id - 12600) % 10
		if err = e.grantActivitySlots(actor, award, sixCampCatalogSlots(sixCampCatalog.MeritTiers[tier-1].Rewards), nil, 1); err != nil {
			return nil, err
		}
		st.Claimed[tier] = true
	}
	if err = writePrivate(actor, "six-camp:achievements", st); err != nil {
		return nil, err
	}
	return award, nil
}
