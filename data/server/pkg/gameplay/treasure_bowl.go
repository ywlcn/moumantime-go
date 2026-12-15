package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

// Local compatibility backend: weekly pool, 70/25/5 percent tiers. These values
// are not claimed to be the original unavailable remote activity definition.
func (e *Engine) bowlWeek() (int64, int64, int64) {
	id, start, end := e.greatWeek()
	return id + 100000, start, end
}
func (e *Engine) bowlMain() any {
	id, start, end := e.bowlWeek()
	return map[string]any{"activityId": id, "type": 162, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start, "beginTime": start, "endTime": end, "endShowTime": end, "settleEndTime": end, "name": "聚宝盆", "sort": 2}
}
func (e *Engine) BowlDaily(r *storage.Role) error {
	if id, _, _ := e.bowlWeek(); !e.rotationAllows(id) {
		return nil
	}
	if Get(r, Key(2004, 5065)) == 0 {
		return nil
	}
	oldToken, currentToken := e.Config.Constants.N("TREASURE_BOWL_COST"), e.Config.Constants.N("TREASURE_BOWL_COST_NEW")
	if oldToken != currentToken {
		if n := Get(r, Key(13005, oldToken)); n > 0 {
			if err := e.Grant(r, NewAward(), currentToken, n); err != nil {
				return err
			}
			if err := Spend(r, oldToken, n); err != nil {
				return err
			}
		}
	}
	id, _, _ := e.bowlWeek()
	day := (e.Sec() + 28800) / 86400
	if state(r)["bowl:week"] != id {
		state(r)["bowl:week"] = id
		state(r)["bowl:draws"] = 0
		e.resetTaskLibrary(r, 103, true)
	}
	if old, ok := state(r)["bowl:day"]; !ok || old < day {
		state(r)["bowl:day"] = day
		r.Set(2132, 0)
		e.resetTaskLibrary(r, 101, true)
		// Login is a presence condition, not a counter to baseline at one.
		r.Set(Key(26010, 101), 0)
	}
	e.resetTaskLibrary(r, 104, false)
	// Power and age milestones use absolute values, not value at activation.
	for _, t := range e.Config.Tables["ComTask"] {
		if t.N("lib") == 104 {
			r.Set(Key(26010, t.N("tid")), 0)
		}
	}
	return nil
}
func (e *Engine) BowlDetail(r *storage.Role) (any, error) {
	id, _, _ := e.bowlWeek()
	rewards := []any{}
	for _, prize := range specialActivities.Bowl {
		rewards = append(rewards, map[string]any{"id": prize.ID, "jackpot": 8, "gear": prize.Gear, "awardId": prize.Item, "count": prize.Count, "clientWeight": prize.Weight})
	}
	unique, err := json.Marshal(map[string]any{"wealthReward": rewards})
	if err != nil {
		return nil, err
	}
	params := []any{}
	for key, value := range map[string]string{"TREASURE_BOWL_POOL": "8", "TREASURE_BOWL_POOL_START_TIME": "0", "TREASURE_BOWL_POOL_END_TIME": "168"} {
		params = append(params, map[string]any{"param": key, "value": value})
	}
	return map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": "bowl-" + specialCatalogVersion, "commonConfig": map[string]any{"mainConfig": e.bowlMain(), "conditionConfig": []any{}, "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": []any{}}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": []any{}, "playerData": "{}"}, nil
}

type bowlNotice struct {
	Player  int64 `json:"playerId" msgpack:"playerId"`
	Item    int64 `json:"itemId" msgpack:"itemId"`
	Count   int64 `json:"count" msgpack:"count"`
	Time    int64 `json:"time" msgpack:"time"`
	Gear    int64 `json:"gear" msgpack:"gear"`
	Jackpot int64 `json:"jackpot" msgpack:"jackpot"`
}

func (e *Engine) Bowl(r *storage.Role, op string, id, count int64) (any, error) {
	current, _, _ := e.bowlWeek()
	if id != current || Get(r, Key(2004, 5065)) == 0 {
		return nil, Deny("treasure bowl unavailable")
	}
	if err := e.BowlDaily(r); err != nil {
		return nil, err
	}
	switch op {
	case "ShareGame":
		// Acknowledges the player's poster action only. No external message is sent.
		r.Set(2132, 1)
		return map[string]any{}, nil
	case "getAwardLeftInfo":
		return map[string]any{}, nil // All local tiers have unlimited stock.
	case "notice":
		list, err := readPrivate[[]bowlNotice](r, "bowl:notices")
		if err != nil {
			return nil, err
		}
		out := map[string]any{"1": []bowlNotice{}, "2": []bowlNotice{}, "3": []bowlNotice{}}
		for _, n := range list {
			key := fmt.Sprint(n.Gear)
			out[key] = append(out[key].([]bowlNotice), n)
		}
		return out, nil
	case "draw":
		if count != 1 && count != e.Config.Constants.N("TREASURE_BOWL_BATCH_DRAW") {
			return nil, Deny("invalid draw count")
		}
		cost := count * e.Config.Constants.N("TREASURE_BOWL_COST_COUNT")
		// Historical task rewards contain the original token. Honor both tokens at
		// a documented 1:1 rate; consume the current token first.
		currentToken, oldToken := e.Config.Constants.N("TREASURE_BOWL_COST_NEW"), e.Config.Constants.N("TREASURE_BOWL_COST")
		n := min(cost, Get(r, Key(13005, currentToken)))
		if Get(r, Key(13005, oldToken)) < cost-n {
			return nil, Deny("insufficient bowl tokens")
		}
		if err := Spend(r, currentToken, n); err != nil {
			return nil, err
		}
		if err := Spend(r, oldToken, cost-n); err != nil {
			return nil, err
		}
		list, err := readPrivate[[]bowlNotice](r, "bowl:notices")
		if err != nil {
			return nil, err
		}
		result := []bowlNotice{}
		weight := int64(0)
		for _, prize := range specialActivities.Bowl {
			weight += prize.Weight
		}
		if weight <= 0 {
			return nil, Deny("bowl reward configuration unavailable")
		}
		for i := int64(0); i < count; i++ {
			roll, err := randomBelow(weight)
			if err != nil {
				return nil, err
			}
			var selected specialBowlPrize
			for _, prize := range specialActivities.Bowl {
				if roll < prize.Weight {
					selected = prize
					break
				}
				roll -= prize.Weight
			}
			if err := e.Grant(r, NewAward(), selected.Item, selected.Count); err != nil {
				return nil, err
			}
			notice := bowlNotice{r.ID, selected.Item, selected.Count, e.Sec()*1000 + i, selected.Gear, 8}
			result = append(result, notice)
			list = append(list, notice)
		}
		if len(list) > 50 {
			list = list[len(list)-50:]
		}
		if err = writePrivate(r, "bowl:notices", list); err != nil {
			return nil, err
		}
		state(r)["bowl:draws"] += count
		r.Set(Key(3132, 8), Get(r, Key(3132, 8))+count)
		return result, nil
	}
	return nil, Deny("unknown bowl operation")
}
