package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) joySkyPVPAdvanceWorld(world *storage.Role, server int64) error {
	b, er := e.joySkyPVPBook(world, server)
	if er != nil {
		return er
	}
	if er = e.joySkyPVPFinalize(b); er != nil {
		return er
	}
	round, _, _, _ := e.joySkyPVPClock()
	r := b.Rounds[round]
	if r == nil {
		return writePrivate(world, joySkyPVPKey(server), b)
	}
	m, er := e.joyCivilMountWorld(world, server, 817)
	if er != nil {
		return er
	}
	if er = e.joySkyPVPAdvance(r, m, e.joyLifeNowMS()); er != nil {
		return er
	}
	return writePrivate(world, joySkyPVPKey(server), b)
}

// Advance through lease boundaries before the current request can renew its lease.
// A disconnected player can therefore never earn the whole elapsed offline time.
func (e *Engine) joySkyPVPAdvance(r *JoyLifePVPRound, m *JoyLifeMountWorld, now int64) error {
	return joyPVPAdvanceTerritories(r, m, now, func(place int64) gameconfig.Row { return e.joyCivilRow("JoylifePvpPlace", 274, place) })
}
func (e *Engine) joySkyPVPSeizeView(r *JoyLifePVPRound, m *JoyLifeMountWorld, place, now int64) map[string]any {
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
	for camp := int64(301); camp <= 304; camp++ {
		list = append(list, map[string]any{"campId": camp, "num": len(counts[camp]), "seizeTime": progress[camp]})
	}
	return map[string]any{"placeId": place, "campId": owner, "seizeCampId": leader, "beginTime": now, "seizeTime": captured, "seize": list}
}
func joySkyPVPCampScores(r *JoyLifePVPRound) map[string]any {
	rows := []any{}
	for camp := int64(301); camp <= 304; camp++ {
		rows = append(rows, map[string]any{"campId": camp, "score": r.CampScore[camp]})
	}
	return map[string]any{"campScoreList": rows}
}
func (e *Engine) joySkyPVPMapList(r *JoyLifePVPRound, m *JoyLifeMountWorld) []any {
	list := []any{}
	for _, row := range e.Config.Tables["JoylifePvpPlace"] {
		if row.N("activity_type") != 274 {
			continue
		}
		place := row.N("id")
		owner := int64(0)
		if row.N("type") >= 301 && row.N("type") <= 304 {
			owner = place
		} else if land := r.Territories[place]; land != nil {
			owner = land.Owner
		}
		counts := joyPVPOccupants(r, m, place, e.joyLifeNowMS())
		members := []any{}
		for camp := int64(301); camp <= 304; camp++ {
			if len(counts[camp]) > 0 {
				members = append(members, map[string]any{"campId": camp, "num": len(counts[camp])})
			}
		}
		list = append(list, map[string]any{"placeId": place, "seizeCampId": owner, "campMember": members})
	}
	return list
}
