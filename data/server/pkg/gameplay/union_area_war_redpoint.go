package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Only the implemented construction feature may light a red point. No reward,
// combat, treasure or welfare availability is inferred from missing live tables.
func (e *Engine) UnionAreaWarRedpoint(shared, actor *storage.Role, players map[string]*storage.Role, activity int64) (any, error) {
	out, err := e.UnionAreaWarFoundation(shared, actor, players, "baseInfo", gameconfig.Row{"activityId": activity})
	if err != nil {
		return nil, err
	}
	result := "0000000000"
	base := out.(map[string]any)
	rank := base["selfRank"].(int64)
	start, end, _ := e.activityPeriod()
	if rank < 1 || rank > unionAreaWarCutoff || e.Sec() < start+86400 || e.Sec() >= end {
		return map[string]any{"data": result}, nil
	}
	detail, er := e.UnionAreaWarCities(shared, actor, players, "stronghold_detail", gameconfig.Row{"activityId": 820, "unionId": base["unionId"].(int64)})
	if er != nil {
		return nil, er
	}
	round, phase := e.unionAreaWarStage()
	if round == 3 && (!detail.(map[string]any)["up"].(bool) || phase != 1) {
		return map[string]any{"data": result}, nil
	}
	state, err := e.unionAreaWarDonateState(actor, start, base["unionId"].(int64))
	if err != nil {
		return nil, err
	}
	age := e.Config.Get("Leader", Get(actor, 5001)).N("leader_age")
	if age <= 0 {
		return map[string]any{"data": result}, nil
	}
	funds := Get(actor, Key(13005, 101000))
	basic := state.Counts[1]
	if funds >= 50 || basic < 3 && funds >= (basic+1)*10 {
		result = "0001000000"
	}
	return map[string]any{"data": result}, nil
}
