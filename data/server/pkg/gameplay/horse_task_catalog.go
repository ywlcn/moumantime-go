package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

//go:embed catalogs/horse_tasks.json
var horseTaskJSON []byte

type horseTaskOffer struct {
	ActivityOffer
	Name string
}

var horseTasks = func() struct {
	Version    int
	Conditions []ActivityObjective
	Mall       []horseTaskOffer
} {
	var c struct {
		Version    int
		Conditions []ActivityObjective
		Mall       []horseTaskOffer
	}
	if err := json.Unmarshal(horseTaskJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Conditions) != 24 || len(c.Mall) != 14 {
		panic("invalid horse task catalog")
	}
	return c
}()

func (e *Engine) IsHorseTaskActivity(id int64) bool {
	current, _, _ := e.horseActivityWeek()
	return id == current
}
func (e *Engine) horseTaskState(r *storage.Role, id int64) (*ActivityProgress, error) {
	current, start, end := e.horseActivityWeek()
	if id != current || Get(r, Key(2004, 8008)) == 0 || e.Sec()*1000 < start || e.Sec()*1000 >= end {
		return nil, Deny("horse task activity unavailable")
	}
	p, err := readPrivate[*ActivityProgress](r, "horse:task-catalog:v1")
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != current {
		p = &ActivityProgress{Period: current}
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
	score := int64(0)
	if state(r)["horse:activity-week"] == current {
		score = max(int64(0), state(r)["horse:activity-score"])
	}
	for _, c := range horseTasks.Conditions {
		p.Progress[c.ID] = score
	}
	return p, nil
}
func (e *Engine) HorseTaskConditions(r *storage.Role) ([]any, []any, error) {
	id, _, _ := e.horseActivityWeek()
	p, err := e.horseTaskState(r, id)
	if err != nil {
		return nil, nil, err
	}
	d := horseTaskRewardDefinition(id)
	configs, data := e.genericConditions(r, d, p)
	for _, raw := range configs {
		row := raw.(map[string]any)
		row["title"] = "争锋任务"
		row["desc"] = "本期赛马累计获得{0}积分"
		if row["type"] == int64(352) {
			row["title"] = "争锋馈赠"
		}
	}
	return configs, data, nil
}
func (e *Engine) DecorateHorseTasks(r *storage.Role, detail map[string]any) (any, error) {
	id, _, _ := e.horseActivityWeek()
	p, err := e.horseTaskState(r, id)
	if err != nil {
		return nil, err
	}
	configs, data, err := e.HorseTaskConditions(r)
	if err != nil {
		return nil, err
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	common["conditionConfig"] = configs
	detail["conditionDataList"] = data
	mall, counts := []any{}, []any{}
	for _, o := range horseTasks.Mall {
		price, fund := "0", ""
		if o.Cost > 0 {
			price = fmt.Sprintf("%d=%d", o.CostItem, o.Cost)
		}
		refresh := 0
		if o.Daily {
			refresh = 1
		}
		shop := 294
		if o.Tier > 0 {
			shop = 293
			fund = fmt.Sprintf("%d|7|0|1", o.Tier)
		}
		mall = append(mall, map[string]any{"activityId": id, "fundParam": fund, "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": o.Name, "shopType": shop, "reward": conditionPrizeString(o.Rewards), "category": 0, "price": price, "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": refresh, "buyLimit": o.Limit, "sort": o.ID, "param": "0|0|0|0", "onePurchaseLimit": o.Limit}})
		counts = append(counts, map[string]any{"mallId": o.ID, "count": p.Buys[e.offerKey(o.ActivityOffer)]})
	}
	common["mallConfig"] = mall
	detail["mallBuyCountList"] = counts
	return detail, stampActivityConfig(detail)
}
func (e *Engine) HorseTaskProject(r *storage.Role) error {
	if Get(r, Key(2004, 8008)) == 0 {
		return nil
	}
	id, _, _ := e.horseActivityWeek()
	p, err := e.horseTaskState(r, id)
	if err != nil {
		return err
	}
	r.Set(15302, p.Tiers[1])
	r.Set(16302, p.Tiers[2])
	return nil
}
func (e *Engine) HorseTaskClaim(r *storage.Role, id int64, ids []int64, fund bool) (*Award, error) {
	p, err := e.horseTaskState(r, id)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, Deny("invalid horse conditions")
	}
	d := horseTaskRewardDefinition(id)
	seen := map[int64]bool{}
	for _, cid := range ids {
		c, er := objective(d, cid)
		if er != nil {
			return nil, er
		}
		if seen[cid] || p.Progress[cid] < c.Target || fund && c.Type != 352 {
			return nil, Deny("horse task incomplete or duplicate")
		}
		seen[cid] = true
	}
	a, err := e.claimGenericActivity(r, d, p, ids, fund)
	if err != nil {
		return nil, err
	}
	if err = writePrivate(r, "horse:task-catalog:v1", p); err != nil {
		return nil, err
	}
	return a, nil
}
func (e *Engine) HorseTaskCommand(r *storage.Role, id int64, op string, args map[string]any) (any, error) {
	p, err := e.horseTaskState(r, id)
	if err != nil {
		return nil, err
	}
	switch op {
	case "buyMall":
		mid, ok := activityNumber(args["mallId"])
		count, valid := activityNumber(args["count"])
		if !ok || !valid || count < 1 || count > 100 {
			return nil, Deny("invalid horse purchase")
		}
		var selected *horseTaskOffer
		for i := range horseTasks.Mall {
			if horseTasks.Mall[i].ID == mid {
				selected = &horseTasks.Mall[i]
				break
			}
		}
		if selected == nil {
			return nil, Deny("unknown horse goods")
		}
		o := selected
		key := e.offerKey(o.ActivityOffer)
		if p.Buys[key]+count > o.Limit || o.Tier > 0 && p.Tiers[o.Tier] {
			return nil, Deny("horse purchase limit")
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
		if err = writePrivate(r, "horse:task-catalog:v1", p); err != nil {
			return nil, err
		}
		if err = e.HorseTaskProject(r); err != nil {
			return nil, err
		}
		return a, nil
	case "getBattlePassRewards":
		ids, er := activityList(args["idList"])
		if er != nil {
			return nil, er
		}
		return e.HorseTaskClaim(r, id, ids, true)
	case "getFundsAward":
		ids := []int64{}
		for _, c := range horseTasks.Conditions {
			if c.Type != 352 || p.Progress[c.ID] < c.Target {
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
		return e.HorseTaskClaim(r, id, ids, true)
	}
	return nil, Deny("unsupported horse catalog command")
}
