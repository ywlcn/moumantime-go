package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
)

const LotteryWheelActivityID int64 = 849

type lotteryWheelState struct{ Period, Day, Wish, Count, Daily, Last int64 }

func lotteryWheelDefinition() ActivityDefinition {
	return activityDefinitionByID(849)
}
func (e *Engine) lotteryWheelState(r *storage.Role) (lotteryWheelState, error) {
	st, err := readPrivate[lotteryWheelState](r, "lottery-wheel:v1")
	if err != nil {
		return st, err
	}
	period, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	if st.Period != period {
		st = lotteryWheelState{Period: period}
	}
	if st.Day != day {
		st.Day = day
		st.Daily = 0
	}
	if st.Wish < 0 || st.Wish > int64(len(activityRewardPools["wheel"][0].Rewards)) || st.Count < 0 || st.Daily < 0 || st.Daily > 100 {
		return st, Deny("invalid lottery state")
	}
	return st, nil
}
func (e *Engine) LotteryWheelProject(r *storage.Role) error {
	if Get(r, Key(2004, 8023)) == 0 {
		return nil
	}
	st, err := e.lotteryWheelState(r)
	if err != nil {
		return err
	}
	r.Set(Key(1327, 849), st.Wish)
	r.Set(Key(2327, 849), st.Count)
	r.Set(4327, st.Last)
	r.Set(5327, st.Daily)
	p, err := e.activityProgress(r, 849)
	if err != nil {
		return err
	}
	p.Progress[1] = st.Count
	p.Progress[2] = st.Count
	if err = saveActivityProgress(r, 849, p); err != nil {
		return err
	}
	return writePrivate(r, "lottery-wheel:v1", st)
}

// The original UI has eight slots. These published local weights total 100;
// the big slot grants one of the three selected, original giant fragments.
func lotteryWheelRows() []map[string]any {
	out := []map[string]any{}
	for i, row := range activityRewardPools["wheel"] {
		out = append(out, map[string]any{"id": i + 1, "sort": i + 1, "isBig": i == 0, "quality": 4, "weight": row.Weight, "rewards": activityPrizeString(row.Rewards, "|")})
	}
	return out
}
func (e *Engine) LotteryWheel(r *storage.Role, op string, args map[string]int64) (any, error) {
	if _, err := e.genericDefinition(r, 849); err != nil {
		return nil, err
	}
	if !e.activityOpen() {
		return nil, Deny("lottery closed")
	}
	st, err := e.lotteryWheelState(r)
	if err != nil {
		return nil, err
	}
	award := NewAward()
	list := []int64{}
	switch op {
	case "setWish":
		wish := args["wishIndex"]
		if wish < 1 || wish > int64(len(activityRewardPools["wheel"][0].Rewards)) {
			return nil, Deny("invalid wish")
		}
		st.Wish = wish
	case "draw":
		n, kind := args["times"], args["drawItemType"]
		if (n != 1 && n != 10) || kind < 0 || kind > 1 || st.Wish == 0 || st.Daily+n > 100 {
			return nil, Deny("invalid lottery draw")
		}
		cost := n * 10
		if n == 10 {
			cost = 90
		}
		item := int64(101000)
		if kind == 1 {
			item = 100000
		}
		if err := Spend(r, item, cost); err != nil {
			return nil, err
		}
		for i := int64(0); i < n; i++ {
			idx, err := activityPoolRoll("wheel")
			if err != nil {
				return nil, err
			}
			choice := int64(0)
			if idx == 0 {
				choice = st.Wish - 1
			}
			prize := activityRewardPools["wheel"][idx].Rewards[choice]
			if err := e.Grant(r, award, prize.Item, prize.Count); err != nil {
				return nil, err
			}
			list = append(list, int64(idx+1))
			if idx == 0 {
				st.Last = prize.Item - 10000
			}
		}
		st.Count += n
		st.Daily += n
	default:
		return nil, Deny("unknown lottery command")
	}
	if err := writePrivate(r, "lottery-wheel:v1", st); err != nil {
		return nil, err
	}
	if err := e.LotteryWheelProject(r); err != nil {
		return nil, err
	}
	return map[string]any{"award": award, "list": list}, nil
}
func decorateLotteryWheel(d ActivityDefinition, detail map[string]any) {
	if d.ID != 849 {
		return
	}
	cfg := detail["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	params := []any{}
	for _, kv := range [][2]string{{"LOTTERY_WHEEL_DRAW_ITEM_ID", "101000"}, {"LOTTERY_WHEEL_DRAW_ITEM_ID2", "100000"}, {"LOTTERY_WHEEL_DRAW_COST_PER_TIME", "10"}, {"LOTTERY_WHEEL_DRAW_COST_TEN_TIME", "90"}, {"LOTTERY_WHEEL_SKIP_ANIM_COUNT", "10"}, {"LOTTERY_WHEEL_MAX_DRAW", "100"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	raw, _ := json.Marshal(map[string]any{"t_s_activity_lottery_wheel": lotteryWheelRows()})
	cfg["uniqueConfig"] = string(raw)
}
