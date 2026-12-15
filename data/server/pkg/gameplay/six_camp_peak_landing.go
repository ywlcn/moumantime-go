package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Only the actual landing request computes the summary; map pings reuse the
// qualification bootstrap without repeatedly scanning top-three ownership.
func (e *Engine) SixCampPeakLandingData(shared, actor *storage.Role, data any) error {
	st, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return err
	}
	if st == nil {
		return Deny("peak roster unavailable")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	top, can, err := e.sixCampPeakLanding(shared, actor, st, u)
	if err != nil {
		return err
	}
	out := data.(map[string]any)
	out["top3Union"] = top
	out["canWorship"] = can
	if out["floor"] == int64(10000) && out["group"] == e.GroupID() {
		camp := int64(100) + out["selfRank"].(int64)
		out["camp"] = camp
		if err := e.sixCampPeakPlacementOffer(actor, camp); err != nil {
			return err
		}
	}
	return nil
}

// Landing ranking is a projection of the same actual map ownership as union rank.
func (e *Engine) sixCampPeakLanding(shared, actor *storage.Role, st *SixCampPeakWorld, u *UnionRegistry) ([]any, bool, error) {
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, false, err
	}
	members := map[int64]int64{}
	camps := map[int64]int64{}
	cities := map[int64]int64{}
	servers := map[int64]int64{}
	for i, c := range st.Candidates {
		if i >= 12 {
			break
		}
		camp := int64(101 + i)
		camps[camp] = c.UnionID
		servers[c.UnionID] = c.ServerID
		cities[e.Config.Get("SixCampType", camp).N("city")] = camp
		for _, id := range c.Members {
			members[id] = c.UnionID
		}
	}
	entered := map[int64]bool{}
	for id, en := range v.Entered {
		g := u.Guilds[en.Union]
		if g != nil && members[id] == en.Union && g.Members[id].Account == en.Account {
			entered[en.Union] = true
		}
	}
	scores := map[int64]int64{}
	seen := map[int64]bool{}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") != 2 {
			continue
		}
		tile, er := e.sixCampPeakCanonicalTile(row.N("tid"))
		if er != nil {
			return nil, false, er
		}
		if seen[tile] {
			continue
		}
		seen[tile] = true
		camp := cities[row.N("city")]
		if t := v.Tiles[tile]; t != nil {
			camp = t.Camp
		}
		uid := camps[camp]
		if entered[uid] {
			scores[uid] += sixCampLocalTerritoryForce
		}
	}
	ids := []int64{}
	for uid := range entered {
		ids = append(ids, uid)
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] != scores[ids[j]] {
			return scores[ids[i]] > scores[ids[j]]
		}
		return ids[i] < ids[j]
	})
	top := []any{}
	for i, id := range ids {
		if i >= 3 {
			break
		}
		top = append(top, map[string]any{"unionId": id, "serverId": servers[id], "name": u.Guilds[id].Name})
	}
	can := false
	own := u.ForRole(actor.ID)
	en, ok := v.Entered[actor.ID]
	receipt, err := readPrivate[*SixCampPeakWorshipReceipt](actor, "six-camp-peak:worship")
	if err != nil {
		return nil, false, err
	}
	if e.Sec() > st.Period+144*3600+60 && st.ImperialSettledAt == st.Period+144*3600 && own != nil && ok && en.Account == actor.Account && en.Union == own.ID && members[actor.ID] == own.ID && (receipt == nil || receipt.Period != st.Period) {
		for _, r := range st.Records {
			if r.CityTid == 1 && r.PlayerID != actor.ID && r.PlayerID > 0 {
				em, exists := v.Entered[r.PlayerID]
				if exists && em.Account != "" {
					can = true
				}
			}
		}
	}
	return top, can, nil
}
