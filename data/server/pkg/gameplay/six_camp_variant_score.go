package gameplay

import "sort"

// Variant detail publishes force=100 for each canonical occupied territory.
// Derive this view from the variant's authoritative map; ordinary/peak ledgers
// and registration order are not substitutes for a current territory score.
func (e *Engine) sixCampVariantGroupMetrics(v *SixCampVariantWorld, g *SixCampVariantGroup, p SixCampVariantProfile, u *UnionRegistry) (map[int64]SixCampGroupMetric, error) {
	forces := map[int64]int64{}
	seen := map[int64]bool{}
	for tid, tile := range g.Tiles {
		id, err := e.sixCampVariantCanonical(p, tid)
		if err != nil {
			return nil, err
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if tile != nil && tile.Camp > 0 {
			forces[tile.Camp] += sixCampLocalTerritoryForce
		}
	}
	out := map[int64]SixCampGroupMetric{}
	ids := []int64{}
	for id, reg := range v.Unions {
		guild := u.Guilds[id]
		if reg.Group != g.Group || guild == nil || len(guild.Members) == 0 {
			continue
		}
		out[id] = SixCampGroupMetric{Force: forces[reg.Camp]}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if out[ids[i]].Force != out[ids[j]].Force {
			return out[ids[i]].Force > out[ids[j]].Force
		}
		return ids[i] < ids[j]
	})
	for i, id := range ids {
		metric := out[id]
		metric.Rank = int64(i + 1)
		out[id] = metric
	}
	return out, nil
}
