package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) sixCampVariantAchievements(r *storage.Role, id int64) (*SixCampAchievements, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampAchievements](r, sixCampVariantKey(id, "achievements"))
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampAchievements{Period: start, Claimed: map[int64]bool{}}
	}
	if v.Claimed == nil {
		v.Claimed = map[int64]bool{}
	}
	return v, nil
}

func (e *Engine) SixCampVariantAchievementConditions(r *storage.Role, id int64) ([]any, []any, error) {
	st, err := e.sixCampVariantPlayer(r, id)
	if err != nil {
		return nil, nil, err
	}
	receipt, err := e.sixCampVariantAchievements(r, id)
	if err != nil {
		return nil, nil, err
	}
	// Earned battle merit is monotonic; pursuit conversion is not ranked battle merit.
	configs, data := []any{}, []any{}
	for i, tier := range sixCampCatalog.MeritTiers {
		cid := int64(12601 + i)
		configs = append(configs, map[string]any{"activityId": id, "conditionId": cid, "type": 126, "title": "军功成就", "desc": "累计获得{0}军功", "param": []string{fmt.Sprint(tier.Threshold), "0"}, "rewards": sixCampCatalogRewards(sixCampTaskThemeRewards(id, i)), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
		data = append(data, map[string]any{"conditionId": cid, "value": fmt.Sprint(st.Merit), "getReward": receipt.Claimed[cid], "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
	}
	return configs, data, nil
}

// Shared world is the authoritative source, including merit earned while defending offline.
func (e *Engine) SixCampVariantAchievementClaim(shared, r *storage.Role, id int64, ids []int64) (*Award, error) {
	profile, ok := SixCampVariant(id)
	start, _, _ := e.activityPeriod()
	if !ok || Get(r, Key(2004, profile.Module)) == 0 || len(ids) == 0 || len(ids) > len(sixCampCatalog.MeritTiers) || e.Sec() >= start+168*3600 {
		return nil, Deny("variant achievement unavailable")
	}
	world, _, err := e.sixCampVariantWorld(shared, profile)
	if err != nil {
		return nil, err
	}
	st := world.Players[r.ID]
	if st == nil || !st.Entered || st.Period != start {
		return nil, Deny("variant achievement entry required")
	}
	receipt, err := e.sixCampVariantAchievements(r, id)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, cid := range ids {
		i := cid - 12601
		if i < 0 || i >= int64(len(sixCampCatalog.MeritTiers)) || seen[cid] || receipt.Claimed[cid] || st.Merit < sixCampCatalog.MeritTiers[i].Threshold {
			return nil, Deny("variant achievement incomplete or claimed")
		}
		seen[cid] = true
	}
	award := NewAward()
	for _, cid := range ids {
		if err = e.grantActivitySlots(r, award, sixCampCatalogSlots(sixCampTaskThemeRewards(id, int(cid-12601))), nil, 1); err != nil {
			return nil, err
		}
		receipt.Claimed[cid] = true
	}
	r.Set(Key(16063, id*10000+1260), st.Merit)
	if err = writePrivate(r, sixCampVariantKey(id, "achievements"), receipt); err != nil {
		return nil, err
	}
	if err = writePrivate(r, sixCampVariantKey(id, "player"), st); err != nil {
		return nil, err
	}
	return award, nil
}
