package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// LycheeRoster exposes only actual registered unions and their still-current,
// pre-deadline members on the actor's server. It never invents opponents.
func (e *Engine) LycheeRoster(world, unions, actor *storage.Role, actual []*storage.Role, unionID int64) (any, error) {
	_, err := e.LycheeBaseData(world, unions, actor, actual)
	if err != nil {
		return nil, err
	}
	ledger, err := ReadLycheeWorld(world)
	if err != nil {
		return nil, err
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	server := Get(actor, 1061)
	season := ledger.Servers[server]
	if unionID == 0 {
		ids := []int64{}
		for id := range season.Entrants {
			if registry.Guilds[id] != nil {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, id := range ids {
			g := registry.Guilds[id]
			list = append(list, map[string]any{"unionId": id, "serverId": server, "name": g.Name})
		}
		return map[string]any{"unionList": list}, nil
	}
	entrant := season.Entrants[unionID]
	g := registry.Guilds[unionID]
	if entrant == nil || g == nil {
		return nil, Deny("lychee registered union unavailable")
	}
	roles := map[int64]*storage.Role{}
	for _, r := range actual {
		roles[r.ID] = r
	}
	roles[actor.ID] = actor
	ids := []int64{}
	for id := range entrant.Members {
		r := roles[id]
		member, current := g.Members[id]
		if r != nil && Get(r, 1061) == server && current && member.Joined == entrant.Members[id] && member.Joined <= season.StartSec+e.Config.Constants.N("LYCHEE_SIGNUP_TIME") {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := g.Members[ids[i]], g.Members[ids[j]]
		if a.Job == b.Job {
			return ids[i] < ids[j]
		}
		return a.Job < b.Job
	})
	list := []any{}
	for _, id := range ids {
		list = append(list, map[string]any{"roleId": id, "position": g.Members[id].Job})
	}
	return map[string]any{"joinMemberInfoList": list, "unionLv": g.Level}, nil
}
