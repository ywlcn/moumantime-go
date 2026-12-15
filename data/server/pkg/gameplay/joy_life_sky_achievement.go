package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type JoySkyAchievements struct {
	Period  int64
	Claimed map[int64]bool
}
type joySkyAchievement struct{ ID, Kind, Threshold, Reward int64 }

// Bounded local liveops policy. Types 301/302 and realm IDs are client facts;
// thresholds and jade rewards are not claimed to reproduce unavailable liveops.
func joySkyAchievementRules() []joySkyAchievement {
	return specialActivities.SkyAchievements
}
func (e *Engine) joySkyAchievements(r *storage.Role) (*JoySkyAchievements, int64, int64, error) {
	start, _, _ := e.activityPeriod()
	st, err := readPrivate[*JoySkyAchievements](r, "joy-sky:achievements")
	if err != nil {
		return nil, 0, 0, err
	}
	if st == nil || st.Period != start {
		st = &JoySkyAchievements{Period: start, Claimed: map[int64]bool{}}
	}
	if st.Claimed == nil {
		st.Claimed = map[int64]bool{}
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if err != nil {
		return nil, 0, 0, err
	}
	if p == nil || p.Period != start {
		return st, 0, 0, nil
	}
	if p.ActivityID != 817 || p.Kind != 274 || e.joyCivilRow("JoylifeState", 274, p.StateID) == nil {
		return nil, 0, 0, Deny("invalid sky achievement state")
	}
	_, power := e.joyCivilProperty(p)
	return st, p.StateID, max(power, joyCivilForge(p).MaxPower), nil
}
func (e *Engine) JoyLifeSkyAchievementConditions(r *storage.Role) ([]any, []any, error) {
	st, realm, power, err := e.joySkyAchievements(r)
	if err != nil {
		return nil, nil, err
	}
	configs, data := []any{}, []any{}
	for _, rule := range joySkyAchievementRules() {
		value, title, desc := realm, "补天境界成就", "达到{0}"
		if rule.Kind == 302 {
			value, title, desc = power, "补天战力成就", "达到{0}战力"
		}
		rewards := activityTaskThemeSlots(817, rule.ID, ActivitySlots{{{101000, rule.Reward}}})
		configs = append(configs, map[string]any{"activityId": 817, "conditionId": rule.ID, "type": rule.Kind, "title": title, "desc": desc, "param": []string{fmt.Sprint(rule.Threshold)}, "rewards": conditionPrizeString(rewards), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
		data = append(data, map[string]any{"conditionId": rule.ID, "value": fmt.Sprint(value), "getReward": st.Claimed[rule.ID], "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
	}
	return configs, data, nil
}
func (e *Engine) JoyLifeSkyAchievementClaim(r *storage.Role, ids []int64) (*Award, error) {
	if !e.JoyLifePublished(r) || len(ids) == 0 || len(ids) > len(joySkyAchievementRules()) {
		return nil, Deny("sky achievement unavailable")
	}
	_, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		return nil, Deny("sky achievement closed")
	}
	st, realm, power, err := e.joySkyAchievements(r)
	if err != nil {
		return nil, err
	}
	rules := map[int64]joySkyAchievement{}
	for _, rule := range joySkyAchievementRules() {
		rules[rule.ID] = rule
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		rule, ok := rules[id]
		value := realm
		if rule.Kind == 302 {
			value = power
		}
		if !ok || seen[id] || st.Claimed[id] || value < rule.Threshold {
			return nil, Deny("sky achievement incomplete or claimed")
		}
		seen[id] = true
	}
	award := NewAward()
	for _, id := range ids {
		if err = e.Grant(r, award, 101000, rules[id].Reward); err != nil {
			return nil, err
		}
		for _, p := range activityTaskThemePrizes(817, id, 0) {
			if err = e.Grant(r, award, p.Item, p.Count); err != nil {
				return nil, err
			}
		}
		st.Claimed[id] = true
	}
	if err = writePrivate(r, "joy-sky:achievements", st); err != nil {
		return nil, err
	}
	return award, nil
}
