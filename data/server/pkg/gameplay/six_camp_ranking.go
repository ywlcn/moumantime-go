package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local weekly single-floor scoreboard. It deliberately does not manufacture
// past venues or claim promotion to floors which have no implemented map.
func (e *Engine) SixCampUnionRank(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	roster, err := e.SixCampRoster(shared, actor, players, "getMemberScoreRank", args)
	if err != nil {
		return nil, err
	}
	v, _, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	reg := v.Unions[args.N("unionId")]
	if reg == nil {
		return nil, Deny("six camp union unavailable")
	}
	metrics, err := e.SixCampGroupMetrics(shared, reg.Group)
	if err != nil {
		return nil, err
	}
	metric, ok := metrics[reg.UnionID]
	if !ok || metric.Rank < 1 || metric.Rank > 6 {
		return nil, Deny("six camp rank unavailable")
	}
	score := int64(0)
	for _, raw := range roster.(map[string]any)["infoList"].([]any) {
		score += gameconfig.Row(raw.(map[string]any)).N("score")
	}
	return map[string]any{"infoList": []any{map[string]any{"round": int64(1), "floorId": int64(10000), "groupId": reg.Group, "rank": metric.Rank, "cityScore": metric.Force, "memberBattleScore": score}}}, nil
}

func sixCampLocalPromoteConfigs() []any {
	out := []any{}
	for _, floor := range []int64{10000, 10001, 10002} {
		reward := ""
		if floor == 10000 {
			reward = specialFixedRewardString("Floor")
		}
		out = append(out, map[string]any{"rankId": floor, "up": int64(0), "score": "1;6|2;5|3;4|4;3|5;2|6;1", "reward": reward})
	}
	return out
}
