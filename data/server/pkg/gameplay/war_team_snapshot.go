package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// WarHomeTeamView supplies the native home/empty team record. Counts/state/food
// are local-only WarDt fields in the original client and need 80090101, not just
// the normal changed-attribute array. Active team snapshots take precedence.
func WarHomeTeamView(r *storage.Role, kind int64) map[string]any {
	return map[string]any{"roleId": r.ID, "soldierType": kind, "soldierCount": Get(r, Key(90041, kind)), "state": Get(r, Key(89041, kind)), "targetType": int64(0), "targetParam": int64(0), "target": Get(r, 21041), "startTime": int64(0), "endTime": int64(0), "pathList": []any{}, "food": Get(r, Key(91041, kind))}
}

// WarCompleteHomeTeams refreshes idle records after actions such as settlement;
// active snapshots always win and deployed troops are never relabelled idle.
func (e *Engine) WarCompleteHomeTeams(r *storage.Role, teams []any) []any {
	seen := map[int64]bool{}
	for _, raw := range teams {
		if team, ok := raw.(map[string]any); ok && gameconfig.Number(team["roleId"]) == r.ID {
			seen[gameconfig.Number(team["soldierType"])] = true
		}
	}
	for _, typ := range e.Config.Tables["SoldierType"] {
		kind := typ.N("tid")
		if !seen[kind] && Get(r, Key(89041, kind)) == 0 {
			teams = append(teams, WarHomeTeamView(r, kind))
		}
	}
	return teams
}
