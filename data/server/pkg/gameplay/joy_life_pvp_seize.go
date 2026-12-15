package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type JoyLifePVPTerritory struct {
	Owner, CapturedMS int64
	HoldNoticeStep    int64
	Progress          map[int64]int64
	Awarded           map[int64]bool
}

func joyPVPOccupants(r *JoyLifePVPRound, m *JoyLifeMountWorld, place, at int64) map[int64][]int64 {
	out := map[int64][]int64{}
	for id, p := range r.Members {
		q := m.Members[id]
		if q != nil && q.Rank >= 1 && q.Rank <= 100 && q.Sect == p.Camp && p.Place == place && joyPVPVisible(p, at) && gameconfig.Number(p.Property["hp"]) > 0 && at >= p.ReviveMS {
			out[p.Camp] = append(out[p.Camp], id)
		}
	}
	for _, ids := range out {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	return out
}
func joyPVPLeader(counts map[int64][]int64) int64 {
	leader, maxCount, tied := int64(0), 0, false
	for camp, ids := range counts {
		if len(ids) > maxCount {
			leader, maxCount, tied = camp, len(ids), false
		} else if len(ids) == maxCount {
			tied = true
		}
	}
	if tied {
		return 0
	}
	return leader
}
func (e *Engine) joyPVPAdvanceWorld(world *storage.Role, server int64) error {
	b, er := e.joyPVPBook(world, server)
	if er != nil {
		return er
	}
	if er = e.joyPVPFinalize(b); er != nil {
		return er
	}
	round, _, _, _ := e.joyPVPClock()
	r := b.Rounds[round]
	if r == nil {
		return writePrivate(world, joyPVPKey(server), b)
	}
	m, er := e.joyMountWorld(world, server)
	if er != nil {
		return er
	}
	if er = e.joyPVPAdvance(r, m, e.joyLifeNowMS()); er != nil {
		return er
	}
	return writePrivate(world, joyPVPKey(server), b)
}

// Advance through lease boundaries before the current request can renew its lease.
// A disconnected player can therefore never earn the whole elapsed offline time.
func (e *Engine) joyPVPAdvance(r *JoyLifePVPRound, m *JoyLifeMountWorld, now int64) error {
	return joyPVPAdvanceTerritories(r, m, now, func(place int64) gameconfig.Row { return e.joyLifeConfig("JoylifePvpPlace", "id", place) })
}
func (e *Engine) joyPVPSeizeView(r *JoyLifePVPRound, m *JoyLifeMountWorld, place, now int64) map[string]any {
	land := r.Territories[place]
	owner, captured := int64(0), int64(0)
	progress := map[int64]int64{}
	if land != nil {
		owner, captured, progress = land.Owner, land.CapturedMS, land.Progress
	}
	counts := joyPVPOccupants(r, m, place, now)
	leader := joyPVPLeader(counts)
	if leader == owner {
		leader = 0
	}
	list := []any{}
	for camp := int64(1); camp <= 4; camp++ {
		list = append(list, map[string]any{"campId": camp, "num": len(counts[camp]), "seizeTime": progress[camp]})
	}
	return map[string]any{"placeId": place, "campId": owner, "seizeCampId": leader, "beginTime": now, "seizeTime": captured, "seize": list}
}
func joyPVPCampScores(r *JoyLifePVPRound) map[string]any {
	rows := []any{}
	for camp := int64(1); camp <= 4; camp++ {
		rows = append(rows, map[string]any{"campId": camp, "score": r.CampScore[camp]})
	}
	return map[string]any{"campScoreList": rows}
}
func (e *Engine) joyPVPMapList(r *JoyLifePVPRound, m *JoyLifeMountWorld) []any {
	list := []any{}
	for place := int64(1); place <= 18; place++ {
		owner := int64(0)
		if place < 5 {
			owner = place
		} else if land := r.Territories[place]; land != nil {
			owner = land.Owner
		}
		counts := joyPVPOccupants(r, m, place, e.joyLifeNowMS())
		members := []any{}
		for camp := int64(1); camp <= 4; camp++ {
			if len(counts[camp]) > 0 {
				members = append(members, map[string]any{"campId": camp, "num": len(counts[camp])})
			}
		}
		list = append(list, map[string]any{"placeId": place, "seizeCampId": owner, "campMember": members})
	}
	return list
}
