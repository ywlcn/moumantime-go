package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Snapshot is derived from the same durable territory and actual defenders used
// by getDefenders. Reading it never creates a battle or resets a depleted city.
func (e *Engine) WarAttackSnapshot(shared, actor *storage.Role, roles map[string]*storage.Role, cities []int64) (any, error) {
	if len(cities) == 0 || len(cities) > 1000 {
		return nil, Deny("invalid city list")
	}
	seen := map[int64]bool{}
	for _, id := range cities {
		row := e.Config.Get("WarCity", id)
		if seen[id] || row == nil || row.N("map") != Get(actor, 71041) {
			return nil, Deny("invalid current map city")
		}
		seen[id] = true
	}
	out := []any{}
	for _, id := range cities {
		v, err := e.WarIntelCommand(shared, actor, roles, "getDefenders", gameconfig.Row{"tid": id})
		if err != nil {
			return nil, err
		}
		row := e.Config.Get("WarCity", id)
		counts := row.A("npc_count")
		if Get(actor, 62041) != 0 {
			counts = row.A("mess_npc_count")
		}
		maxCount := int64(0)
		for _, n := range counts {
			count := gameconfig.Number(n)
			if count < 0 || maxCount > 9007199254740991-count {
				return nil, Deny("invalid NPC maximum")
			}
			maxCount += count
		}
		data := v.(map[string]any)
		data["tid"] = id
		data["npcMax"] = maxCount
		out = append(out, data)
	}
	return out, nil
}
