package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) SixCampPeakUnionTile(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if _, err := e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": args.N("activityId"), "floorId": int64(10000), "groupId": e.GroupID()}); err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.Guilds[args.N("unionId")]
	if g == nil || len(g.Members) == 0 {
		return nil, Deny("peak territory target unavailable")
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	var camp int64
	if roster != nil {
		for i, c := range roster.Candidates {
			if i >= 12 {
				break
			}
			if c.UnionID == g.ID {
				camp = int64(101 + i)
				break
			}
		}
	}
	if camp == 0 {
		return nil, Deny("peak territory target outside frozen group")
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for id, owner := range m.TileCamps {
		if owner != camp {
			continue
		}
		canonical, er := e.sixCampPeakCanonicalTile(id)
		if er != nil {
			return nil, er
		}
		if !seen[canonical] {
			seen[canonical] = true
			ids = append(ids, canonical)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return map[string]any{"tileIds": ids}, nil
}
