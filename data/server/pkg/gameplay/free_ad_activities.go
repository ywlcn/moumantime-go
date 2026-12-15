package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const FreeAdGiftID int64 = 300201
const FreeAdWatchID int64 = 300203

// These schedules and reward tiers are local compatibility rules. cfg556
// contains the UI contracts and unlocks, but no backend activity instances.
func freeAdUnlock(id int64) int64 {
	return specialFreeAd(id).Unlock
}

func (e *Engine) freeAdMain(id int64) any {
	config := specialFreeAd(id)
	typ, name := config.Type, config.Name
	return map[string]any{"activityId": id, "type": typ, "childType": 1, "serverId": e.ServerID(), "beginShowTime": int64(1577836800000), "beginTime": int64(1577836800000), "endTime": int64(4102444800000), "endShowTime": int64(4102444800000), "settleEndTime": int64(4102444800000), "name": name, "sort": 5}
}

func freeAdKey(id int64, part string) string { return fmt.Sprintf("free-ad:%d:%s", id, part) }

// Local FreeAdGift opens immediately. Its client trigger is an acknowledgement,
// not authority to move the daily start time or advance a reward condition.
func (e *Engine) AcknowledgeFreeGift(r *storage.Role, field, value int64) error {
	if Get(r, Key(2004, freeAdUnlock(FreeAdGiftID))) == 0 {
		return Deny("free gift locked")
	}
	now := e.Sec()
	day := (now + 28800) / 86400
	if field == 11063 {
		if value < now-300 || value > now+300 {
			return Deny("invalid free gift trigger acknowledgement")
		}
		old := Get(r, 11063)
		if old <= 0 || old > now || (old+28800)/86400 != day {
			r.Set(11063, now)
		}
		return nil
	}
	if field != 12063 || value < 0 || value > 1 || Get(r, 11063) <= 0 || (Get(r, 11063)+28800)/86400 != day {
		return Deny("invalid free gift popup acknowledgement")
	}
	r.Set(12063, value)
	return nil
}

func (e *Engine) FreeAdDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["free-ad:day"]; ok && old >= day {
		return
	}
	state(r)["free-ad:day"] = day
	r.Set(15063, 0)
	for _, id := range []int64{FreeAdGiftID, FreeAdWatchID} {
		state(r)[freeAdKey(id, "count")] = 0
		for _, tier := range specialFreeAd(id).Tiers {
			delete(state(r), freeAdKey(id, fmt.Sprintf("claim:%d", tier.ID)))
		}
	}
}

func freeAdConditions(r *storage.Role, id int64) ([]any, []any) {
	config := specialFreeAd(id)
	typ := config.Type
	configs, data := []any{}, []any{}
	for _, rule := range config.Tiers {
		tier, threshold := rule.ID, rule.Threshold
		configs = append(configs, map[string]any{"activityId": id, "conditionId": tier, "type": typ, "title": "每日免费福利", "desc": "累计免费领取 {0} 次", "param": []string{fmt.Sprint(threshold)}, "rewards": conditionPrizeString(activityTaskThemeSlots(id, tier, rule.Rewards)), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
		data = append(data, map[string]any{"conditionId": tier, "value": fmt.Sprint(state(r)[freeAdKey(id, "count")]), "getReward": state(r)[freeAdKey(id, fmt.Sprintf("claim:%d", tier))] != 0, "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
	}
	return configs, data
}

func (e *Engine) FreeAdDetail(r *storage.Role, id int64) (any, error) {
	if mod := freeAdUnlock(id); mod == 0 || Get(r, Key(2004, mod)) == 0 {
		return nil, Deny("free activity locked")
	}
	e.FreeAdDaily(r)
	configs, data := freeAdConditions(r, id)
	params := []any{map[string]any{"param": "dayLimitCount", "value": fmt.Sprint(specialFreeAd(id).DailyLimit)}}
	if id == FreeAdGiftID {
		// AdTriggerGiftActivity parses both fields with parseInt. Missing values
		// become NaN, causing ActivityEntranceSlot to continuously rebuild the
		// entire activity bar and discard pointer-down targets before release.
		// Local free gifts open immediately and last until the client's day end.
		params = []any{map[string]any{"param": "triggerTime", "value": "0"}, map[string]any{"param": "duration", "value": "86400"}}
	}
	return stampedActivityDetail(map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": "free-ad-catalog-" + specialCatalogVersion, "commonConfig": map[string]any{"mainConfig": e.freeAdMain(id), "conditionConfig": configs, "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": []any{}}, "uniqueConfig": "{}"}, "conditionDataList": data, "mallBuyCountList": []any{}, "playerData": "{}"}, nil)
}

func (e *Engine) FreeAdAdvance(r *storage.Role, id int64) error {
	if _, err := e.FreeAdDetail(r, id); err != nil {
		return err
	}
	key := freeAdKey(id, "count")
	n := state(r)[key]
	limit := specialFreeAd(id).DailyLimit
	if id == FreeAdGiftID {
		// Retrying before claiming the current gift must not unlock another tier.
		if n > 0 && state(r)[freeAdKey(id, fmt.Sprintf("claim:%d", n))] == 0 {
			return nil
		}
	}
	if n >= limit {
		return Deny("free activity daily limit")
	}
	state(r)[key] = n + 1
	if id == FreeAdWatchID {
		r.Set(15063, n+1)
	}
	return nil
}

func (e *Engine) FreeAdClaim(r *storage.Role, id int64, ids []int64) (*Award, error) {
	if _, err := e.FreeAdDetail(r, id); err != nil {
		return nil, err
	}
	rules := map[int64]specialRewardTier{}
	for _, rule := range specialFreeAd(id).Tiers {
		rules[rule.ID] = rule
	}
	if len(ids) == 0 || len(ids) > len(rules) {
		return nil, Deny("invalid free reward list")
	}
	seen := map[int64]bool{}
	for _, tier := range ids {
		rule, exists := rules[tier]
		if !exists || seen[tier] || state(r)[freeAdKey(id, "count")] < rule.Threshold || state(r)[freeAdKey(id, fmt.Sprintf("claim:%d", tier))] != 0 {
			return nil, Deny("free reward unavailable")
		}
		seen[tier] = true
	}
	a := NewAward()
	for _, tier := range ids {
		if err := e.grantActivitySlots(r, a, activityTaskThemeSlots(id, tier, rules[tier].Rewards), nil, 1); err != nil {
			return nil, err
		}
		state(r)[freeAdKey(id, fmt.Sprintf("claim:%d", tier))] = 1
	}
	return a, nil
}
