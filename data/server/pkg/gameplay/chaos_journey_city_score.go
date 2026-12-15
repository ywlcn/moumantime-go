package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) ChaosCityScoreAccounts(world, actor *storage.Role, activity int64) ([]string, error) {
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	if info["tier"].(int64) != 1 {
		return nil, Deny("chaos score qualification required")
	}
	return e.ChaosCityRosterAccounts(world, actor, activity, 1, info["groupId"].(int64), false)
}

// The local weekly group never promotes, so one real group entry describes its
// accumulated combat glory. Local rank points equal actual whole-guard kills.
func (e *Engine) ChaosCityScoreDetail(world, actor *storage.Role, roles map[string]*storage.Role, activity, target int64) (any, error) {
	if target <= 0 {
		return nil, Deny("chaos score guild required")
	}
	if _, err := e.ChaosCityScoreAccounts(world, actor, activity); err != nil {
		return nil, err
	}
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	group := v.(map[string]any)["groupId"].(int64)
	v, err = e.ChaosCityRosterView(world, actor, roles, activity, 1, group, false)
	if err != nil {
		return nil, err
	}
	for _, raw := range v.(map[string]any)["unionList"].([]any) {
		row := raw.(map[string]any)
		if row["unionId"].(int64) != target {
			continue
		}
		glory, er := strconv.ParseInt(row["militaryGlory"].(string), 10, 64)
		if er != nil {
			return nil, er
		}
		detail := map[string]any{"groupId": group, "tier": int64(1), "unionScore": glory / 1000, "militaryGlory": glory, "rank": row["rank"]}
		return map[string]any{"detailList": []any{detail}, "totalMilitaryGlory": glory, "totalUnionScore": glory / 1000}, nil
	}
	return nil, Deny("chaos score guild outside actual group")
}
