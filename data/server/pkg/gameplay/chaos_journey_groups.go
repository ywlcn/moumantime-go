package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Local weekly plan exposes the existing actual frozen roster without claiming
// that city combat or promotion between tiers is implemented.
func (e *Engine) ChaosJourneyCityGroups(world, actor *storage.Role, activity int64) (any, error) {
	if _, err := e.ChaosJourneyCityInfo(world, actor, activity, 0); err != nil {
		return nil, err
	}
	book, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	if book != nil {
		for _, g := range book.Guilds {
			if g != nil && g.Group > 0 && len(g.Members) > 0 {
				seen[g.Group] = true
			}
		}
	}
	ids := []int64{}
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	groups := []any{}
	for _, id := range ids {
		groups = append(groups, map[string]any{"groupId": id, "tier": int64(1)})
	}
	plan := []any{}
	for day := 1; day <= 5; day++ {
		plan = append(plan, map[string]any{"day": day, "tier1GroupCount": len(ids), "tier2GroupCount": 0, "tier3GroupCount": 0})
	}
	return map[string]any{"groupList": groups, "dayGroupPlanList": plan}, nil
}
