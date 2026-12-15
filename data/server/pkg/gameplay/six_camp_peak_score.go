package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) SixCampPeakGroupScore(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	base, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": args.N("activityId")})
	if err != nil {
		return nil, err
	}
	b := base.(map[string]any)
	rank := gameconfig.Number(b["selfRank"])
	uid := args.N("unionId")
	if rank <= 0 || rank > 12 || uid != gameconfig.Number(b["unionId"]) {
		return nil, Deny("peak score participant or union mismatch")
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	camps := map[int64]int64{}
	cityCamps := map[int64]int64{}
	scores := map[int64]int64{}
	ids := []int64{}
	for i, c := range roster.Candidates {
		if i >= 12 {
			break
		}
		g := u.Guilds[c.UnionID]
		if g == nil || len(g.Members) == 0 {
			continue
		}
		camp := int64(101 + i)
		camps[camp] = g.ID
		cityCamps[e.Config.Get("SixCampType", camp).N("city")] = camp
		ids = append(ids, g.ID)
	}
	seen := map[int64]bool{}
	for _, tile := range e.Config.Tables["SixCampTile"] {
		if tile.N("mapType") != 2 {
			continue
		}
		id, er := e.sixCampPeakCanonicalTile(tile.N("tid"))
		if er != nil {
			return nil, er
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		camp := cityCamps[tile.N("city")]
		if state := v.Tiles[id]; state != nil {
			camp = state.Camp
		}
		if owner := camps[camp]; owner > 0 {
			scores[owner] += sixCampLocalTerritoryForce
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] != scores[ids[j]] {
			return scores[ids[i]] > scores[ids[j]]
		}
		return ids[i] < ids[j]
	})
	ownRank := int64(0)
	for i, id := range ids {
		if id == uid {
			ownRank = int64(i + 1)
		}
	}
	if ownRank == 0 {
		return nil, Deny("peak score roster unavailable")
	}
	return map[string]any{"groupScoreInfoList": []any{map[string]any{"floor": int64(10000), "groupId": e.GroupID(), "score": scores[uid], "rank": ownRank}}}, nil
}
