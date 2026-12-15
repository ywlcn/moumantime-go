package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

//go:embed catalogs/chaos_fund.json
var chaosFundJSON []byte

type chaosFundOffer struct {
	ActivityOffer
	Name string
}

var chaosFunds = func() struct {
	Version    int
	Conditions []ActivityObjective
	Mall       []chaosFundOffer
} {
	var c struct {
		Version    int
		Conditions []ActivityObjective
		Mall       []chaosFundOffer
	}
	if err := json.Unmarshal(chaosFundJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Conditions) != 12 || len(c.Mall) != 2 {
		panic("invalid chaos fund catalog")
	}
	return c
}()

func IsChaosFundOffer(mid int64) bool     { return mid == 41001 || mid == 41002 }
func IsChaosFundCondition(cid int64) bool { return cid >= 58001 && cid <= 58012 }
func (e *Engine) ChaosFundConditions(r *storage.Role) ([]any, []any, error) {
	p, err := e.chaosFundState(r, 818)
	if err != nil {
		return nil, nil, err
	}
	configs, data := e.genericConditions(r, applyActivityTaskThemeRewards(ActivityDefinition{ID: 818, Type: 270, Funds: true, Conditions: chaosFunds.Conditions}), p)
	for _, raw := range configs {
		c := raw.(map[string]any)
		c["title"] = "游历秘令"
		c["desc"] = "本期完成{0}次探索事件"
	}
	return configs, data, nil
}
func (e *Engine) chaosFundState(r *storage.Role, id int64) (*ActivityProgress, error) {
	if id != 818 || Get(r, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos fund unavailable")
	}
	period, _, _ := e.activityPeriod()
	p, err := readPrivate[*ActivityProgress](r, "chaos:fund:v1")
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != period {
		p = &ActivityProgress{Period: period}
	}
	if p.Claim == nil {
		p.Claim = map[string]bool{}
	}
	if p.Options == nil {
		p.Options = map[string][]int64{}
	}
	if p.Buys == nil {
		p.Buys = map[string]int64{}
	}
	if p.Tiers == nil {
		p.Tiers = map[int64]bool{}
	}
	if p.Progress == nil {
		p.Progress = map[int64]int64{}
	}
	s, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	score := int64(0)
	if s != nil && s.Period == period {
		score = max(int64(0), s.Score)
	}
	for _, c := range chaosFunds.Conditions {
		p.Progress[c.ID] = score
	}
	return p, nil
}
func (e *Engine) DecorateChaosFund(r *storage.Role, detail map[string]any) (any, error) {
	p, err := e.chaosFundState(r, 818)
	if err != nil {
		return nil, err
	}
	d := applyActivityTaskThemeRewards(ActivityDefinition{ID: 818, Type: 270, Funds: true, Conditions: chaosFunds.Conditions})
	configs, data := e.genericConditions(r, d, p)
	for _, raw := range configs {
		c := raw.(map[string]any)
		c["title"] = "游历秘令"
		c["desc"] = "本期完成{0}次探索事件"
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	common["conditionConfig"] = append(common["conditionConfig"].([]any), configs...)
	detail["conditionDataList"] = append(detail["conditionDataList"].([]any), data...)
	for _, o := range chaosFunds.Mall {
		row := map[string]any{"activityId": int64(818), "fundParam": fmt.Sprintf("%d|7|0|1", o.Tier), "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": o.Name, "shopType": 335, "reward": "0", "category": 0, "price": fmt.Sprintf("%d=%d", o.CostItem, o.Cost), "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": 0, "buyLimit": 1, "sort": o.ID, "param": "0|0|0|0", "onePurchaseLimit": 1}}
		common["mallConfig"] = append(common["mallConfig"].([]any), row)
		detail["mallBuyCountList"] = append(detail["mallBuyCountList"].([]any), map[string]any{"mallId": o.ID, "count": p.Buys[e.offerKey(o.ActivityOffer)]})
	}
	e.projectGenericActivity(r, d, p)
	return detail, stampActivityConfig(detail)
}

// Daily attack privilege backfills elapsed active days once per weekly ledger.
func (e *Engine) ChaosFundProject(r *storage.Role) error {
	if Get(r, Key(2004, 8022)) == 0 {
		return nil
	}
	p, err := e.chaosFundState(r, 818)
	if err != nil {
		return err
	}
	e.projectGenericActivity(r, ActivityDefinition{ID: 818, Type: 270, Funds: true, Conditions: chaosFunds.Conditions}, p)
	start, end, _ := e.activityPeriod()
	if p.Tiers[1] && e.Sec() >= start+86400 {
		days := (min(e.Sec(), end-1) - start) / 86400
		per, er := strconv.ParseInt(explorationParameters("Chaos")["CHAOS_JOURNEY_EXT_ATK_COUNT"], 10, 64)
		if er != nil || per < 0 || per > 100 {
			return fmt.Errorf("invalid chaos fund daily bonus")
		}
		target := days * per
		got := p.Buys["attack-privilege"]
		if target > got {
			if err = e.Grant(r, NewAward(), 176050, target-got); err != nil {
				return err
			}
			p.Buys["attack-privilege"] = target
		}
	}
	return writePrivate(r, "chaos:fund:v1", p)
}

func (e *Engine) ChaosFundClaim(r *storage.Role, id int64, ids []int64, fund bool) (*Award, error) {
	p, err := e.chaosFundState(r, id)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, Deny("invalid chaos fund conditions")
	}
	d := applyActivityTaskThemeRewards(ActivityDefinition{ID: id, Type: 270, Funds: true, Conditions: chaosFunds.Conditions})
	seen := map[int64]bool{}
	for _, cid := range ids {
		c, er := objective(d, cid)
		if er != nil {
			return nil, er
		}
		if seen[cid] || p.Progress[cid] < c.Target || fund && c.Type != 580 {
			return nil, Deny("chaos fund task incomplete or duplicate")
		}
		seen[cid] = true
	}
	a, err := e.claimGenericActivity(r, d, p, ids, fund)
	if err != nil {
		return nil, err
	}
	if err = writePrivate(r, "chaos:fund:v1", p); err != nil {
		return nil, err
	}
	return a, nil
}
func (e *Engine) ChaosFundCommand(r *storage.Role, id int64, op string, args map[string]any) (any, error) {
	start, end, _ := e.activityPeriod()
	if e.Sec() < start+86400 || e.Sec() >= end {
		return nil, Deny("chaos fund activity closed")
	}
	p, err := e.chaosFundState(r, id)
	if err != nil {
		return nil, err
	}
	switch op {
	case "buyMall":
		mid, ok := activityNumber(args["mallId"])
		count, valid := activityNumber(args["count"])
		if !ok || !valid || count < 1 || count > 100 {
			return nil, Deny("invalid chaos fund purchase")
		}
		var selected *chaosFundOffer
		for i := range chaosFunds.Mall {
			if chaosFunds.Mall[i].ID == mid {
				selected = &chaosFunds.Mall[i]
				break
			}
		}
		if selected == nil {
			return nil, Deny("unknown chaos fund goods")
		}
		o := selected
		key := e.offerKey(o.ActivityOffer)
		if p.Buys[key]+count > o.Limit || o.Tier > 0 && p.Tiers[o.Tier] {
			return nil, Deny("chaos fund purchase limit")
		}
		if o.Cost > 0 {
			if err = Spend(r, o.CostItem, o.Cost*count); err != nil {
				return nil, err
			}
		}
		a := NewAward()
		if err = e.grantActivitySlots(r, a, o.Rewards, nil, count); err != nil {
			return nil, err
		}
		p.Buys[key] += count
		if o.Tier > 0 {
			p.Tiers[o.Tier] = true
		}
		if err = writePrivate(r, "chaos:fund:v1", p); err != nil {
			return nil, err
		}
		if err = e.ChaosFundProject(r); err != nil {
			return nil, err
		}
		return a, nil
	case "getBattlePassRewards":
		ids, er := activityList(args["idList"])
		if er != nil {
			return nil, er
		}
		return e.ChaosFundClaim(r, id, ids, true)
	case "getFundsAward":
		ids := []int64{}
		for _, c := range chaosFunds.Conditions {
			if c.Type != 580 || p.Progress[c.ID] < c.Target {
				continue
			}
			eligible := !p.Claim[objectiveKey(c.ID, 0)]
			for tier := int64(1); tier <= 2; tier++ {
				eligible = eligible || p.Tiers[tier] && !p.Claim[objectiveKey(c.ID, tier)]
			}
			if eligible {
				ids = append(ids, c.ID)
			}
		}
		return e.ChaosFundClaim(r, id, ids, true)
	}
	return nil, Deny("unsupported chaos fund catalog command")
}
