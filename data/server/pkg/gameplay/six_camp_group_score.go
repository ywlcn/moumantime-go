package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Shared with the local activity's actual sixCampNpcConfigs.force values.
const sixCampLocalTerritoryForce int64 = 100

type SixCampGroupMetric struct{ Force, Rank int64 }

func (e *Engine) SixCampGroupMetrics(shared *storage.Role, group int64) (map[int64]SixCampGroupMetric, error) {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	tiles, _, err := e.sixCampTiles(v, u, group)
	if err != nil {
		return nil, err
	}
	state, err := readPrivate[*SixCampTilesState](shared, fmt.Sprintf("six-camp:tiles:%d:%d", v.Period, group))
	if err != nil {
		return nil, err
	}
	forces := map[int64]int64{}
	seen := map[int64]bool{}
	for _, raw := range tiles {
		row := gameconfig.Row(raw.(map[string]any))
		id, er := e.sixCampCanonicalTile(row.N("tileTid"))
		if er != nil {
			return nil, er
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		camp := row.N("camp")
		if state != nil && state.Rows[id] != nil {
			camp = state.Rows[id].Camp
		}
		if camp > 0 {
			forces[camp] += sixCampLocalTerritoryForce
		}
	}
	ids := []int64{}
	out := map[int64]SixCampGroupMetric{}
	for id, reg := range v.Unions {
		if g := u.Guilds[id]; reg.Group == group && g != nil && len(g.Members) > 0 {
			ids = append(ids, id)
			out[id] = SixCampGroupMetric{Force: forces[reg.Camp]}
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if out[ids[i]].Force != out[ids[j]].Force {
			return out[ids[i]].Force > out[ids[j]].Force
		}
		return ids[i] < ids[j]
	})
	for i, id := range ids {
		m := out[id]
		m.Rank = int64(i + 1)
		out[id] = m
	}
	return out, nil
}

func (e *Engine) SixCampGroupMemberScore(shared *storage.Role, players map[string]*storage.Role, unionID int64) (int64, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, err
	}
	g := u.Guilds[unionID]
	if g == nil {
		return 0, Deny("six camp union missing")
	}
	total := int64(0)
	for id, member := range g.Members {
		p := players[member.Account]
		if p == nil || p.ID != id {
			return 0, Deny("six camp group members changed; retry")
		}
		score, er := e.sixCampScoreLedger(p)
		if er != nil {
			return 0, er
		}
		total += score.Score
	}
	return total, nil
}
