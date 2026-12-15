package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local world grouping has one tier. Guild IDs give stable display order; this
// preview order is not a battle result, merit score, or reward ranking.
func (e *Engine) WarPreview(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if err = e.WarUnionQualification(own); err != nil {
		return nil, err
	}
	ids := []int64{}
	for id, g := range u.Guilds {
		if e.WarUnionQualification(g) != nil {
			continue
		}
		leader, ok := g.Members[g.Leader]
		if !ok {
			continue
		}
		r := roles[leader.Account]
		if r == nil || r.ID != leader.ID {
			return nil, ErrUnionParticipants
		}
		if Get(r, Key(2004, 5006)) == 0 || Get(r, 71041) != Get(actor, 71041) || Get(r, 63041) != Get(actor, 63041) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	mine := int64(0)
	for i, id := range ids {
		if id == own.ID {
			mine = int64(i + 1)
		}
	}
	if mine == 0 {
		return nil, Deny("guild has no current world enrollment")
	}
	if op == "getPreviewInfo" {
		return map[string]any{"unionIdList": ids, "myUnionGroup": int64(1), "myUnionRank": mine, "totalGroupCount": int64(1)}, nil
	}
	if op != "getPreviewDetail" {
		return nil, Deny("unknown war preview")
	}
	groups, starts, counts := args.A("group"), args.A("startRank"), args.A("count")
	if len(groups) == 0 || len(groups) > 20 || len(groups) != len(starts) || len(groups) != len(counts) {
		return nil, Deny("invalid preview batch")
	}
	out := []any{}
	for i, group := range groups {
		start, count := gameconfig.Number(starts[i]), gameconfig.Number(counts[i])
		if gameconfig.Number(group) != 1 || start < 0 || count <= 0 || start > 100000 || count > 10000 {
			return nil, Deny("invalid preview page")
		}
		end := min(int64(len(ids)), start+count)
		page := []int64{}
		if start < end {
			page = append(page, ids[start:end]...)
		}
		out = append(out, map[string]any{"unionList": page})
	}
	return out, nil
}
