package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type SageDivineDraw struct {
	Events []int64        `json:"events"`
	Opened map[int64]bool `json:"opened"`
	Bakes  int64          `json:"bakes"`
}

// Local draw distribution: three bake events plus two uniformly chosen
// refinement/drill events, shuffled once and durably committed with payment.
// The original client supplies event semantics and costs, not server odds.
func (e *Engine) SageDivine(r *storage.Role, op string, value int64) (any, error) {
	if Get(r, Key(2004, 942)) == 0 {
		return nil, Deny("sage divination locked")
	}
	draw, err := readPrivate[*SageDivineDraw](r, "sage:divine")
	if err != nil {
		return nil, err
	}
	if op == "happen" {
		if value != 1 && value != 10 {
			return nil, Deny("invalid sage draw count")
		}
		if value == 10 && Get(r, 6319) < e.Config.Constants.N("NATION_FORTUNE_TEN_UNLOCK") {
			return nil, Deny("sage ten draw locked")
		}
		if Get(r, 3319) > 0 {
			return nil, Deny("complete current sage draw first")
		}
		key := "NATION_FORTUNE_SINGLE_COSTS"
		if value == 10 {
			key = "NATION_FORTUNE_MULTIPLET_COSTS"
		}
		costText, _ := e.Config.Constants[key].(string)
		cost := strings.Split(costText, "=")
		if len(cost) != 2 {
			return nil, Deny("sage draw cost unavailable")
		}
		id, er := strconv.ParseInt(cost[0], 10, 64)
		if er != nil {
			return nil, er
		}
		n, er := strconv.ParseInt(cost[1], 10, 64)
		if er != nil || n <= 0 {
			return nil, Deny("invalid sage draw cost")
		}
		draw = &SageDivineDraw{Events: []int64{31, 31, 31}, Opened: map[int64]bool{}}
		pool := []int64{11, 12, 13, 14, 21, 22, 23, 24, 25}
		for i := 0; i < 2; i++ {
			x, er := randomBelow(int64(len(pool)))
			if er != nil {
				return nil, er
			}
			draw.Events = append(draw.Events, pool[x])
		}
		for i := len(draw.Events) - 1; i > 0; i-- {
			x, er := randomBelow(int64(i + 1))
			if er != nil {
				return nil, er
			}
			draw.Events[i], draw.Events[x] = draw.Events[x], draw.Events[i]
		}
		if err = Spend(r, id, n); err != nil {
			return nil, err
		}
		r.Set(1319, 1)
		r.Set(2319, 1)
		r.Set(3319, value)
		for i := int64(0); i < 5; i++ {
			r.Set(Key(4319, i), 0)
		}
		return map[string]any{}, writePrivate(r, "sage:divine", draw)
	}
	if op != "divine" || value < 0 || value >= 5 {
		return nil, Deny("invalid sage event index")
	}
	if Get(r, 3319) <= 0 || draw == nil || len(draw.Events) != 5 {
		return nil, Deny("no active sage draw")
	}
	if draw.Opened[value] {
		return nil, Deny("sage event already opened")
	}
	if draw.Opened == nil {
		draw.Opened = map[int64]bool{}
	}
	event := draw.Events[value]
	draw.Opened[value] = true
	r.Set(Key(4319, value), event)
	switch event / 10 {
	case 1:
		r.Set(1319, min(5, Get(r, 1319)+event%10))
	case 2:
		count := Get(r, 2319)
		switch event % 10 {
		case 1, 2, 3:
			count += event % 10
		case 4:
			count *= 2
		case 5:
			count *= 3
		default:
			return nil, Deny("unknown sage drill")
		}
		r.Set(2319, min(8, count))
	case 3:
		draw.Bakes++
	default:
		return nil, Deny("unknown sage event")
	}
	award := NewAward()
	if draw.Bakes == 3 {
		rewardText, _ := e.Config.Constants["NATION_FORTUNE_REWARD"].(string)
		rows := strings.Split(rewardText, "|")
		q := Get(r, 1319)
		if q < 1 || q > int64(len(rows)) {
			return nil, Deny("sage reward unavailable")
		}
		for _, pair := range strings.Split(rows[q-1], ";") {
			parts := strings.Split(pair, "=")
			if len(parts) != 2 {
				return nil, Deny("invalid sage reward")
			}
			id, er := strconv.ParseInt(parts[0], 10, 64)
			if er != nil {
				return nil, er
			}
			n, er := strconv.ParseInt(parts[1], 10, 64)
			if er != nil || n <= 0 {
				return nil, Deny("invalid sage reward amount")
			}
			if err = e.Grant(r, award, id, n*Get(r, 2319)*Get(r, 3319)); err != nil {
				return nil, err
			}
		}
		r.Set(6319, Get(r, 6319)+Get(r, 3319))
		r.Set(3319, 0)
	}
	return map[string]any{"reward": award}, writePrivate(r, "sage:divine", draw)
}
