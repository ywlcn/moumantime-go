package gameplay

import (
	"shiguang/pkg/storage"
)

// Only the last committed lease and qualification snapshot may accrue across a
// day boundary. Legacy rounds without a snapshot retain their committed scores.
func (e *Engine) joyCivilPVPFinalize(b *JoyLifePVPBook) error {
	for n, r := range b.Rounds {
		cutoff := (b.Period + n*86400) * 1000
		if r.Ended || e.joyLifeNowMS() < cutoff {
			continue
		}
		historical := &JoyLifeMountWorld{Members: map[int64]*JoyLifeMountMember{}}
		for id, p := range r.Members {
			if r.Eligible[id] {
				historical.Members[id] = &JoyLifeMountMember{Sect: p.Camp, Rank: 1}
			}
		}
		if r.SeizeMS > 0 && r.SeizeMS <= cutoff {
			if err := e.joyCivilPVPAdvance(r, historical, cutoff); err != nil {
				return err
			}
		}
		joyPVPEndRound(r, cutoff)
	}
	return nil
}

func (e *Engine) JoyLifeCivilPVPEndPending(world, actor *storage.Role) (bool, error) {
	b, err := e.joyCivilPVPBook(world, Get(actor, 1061))
	if err != nil {
		return false, err
	}
	if err = e.joyCivilPVPFinalize(b); err != nil {
		return false, err
	}
	pending := false
	for n, r := range b.Rounds {
		if r.Ended && n > b.Read[actor.ID] && r.Members[actor.ID] != nil {
			pending = true
		}
	}
	return pending, writePrivate(world, joyCivilPVPKey(Get(actor, 1061)), b)
}

func (e *Engine) JoyLifeCivilPVPEnd(world, actor *storage.Role, activity int64) (any, error) {
	if activity != 816 || !e.JoyLifePublished(actor) {
		return nil, Deny("joy life end summary locked")
	}
	selected, err := readPrivate[int64](actor, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if selected != 816 || Get(actor, 16180) != 816 {
		return nil, Deny("civilization not current")
	}
	b, err := e.joyCivilPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilPVPFinalize(b); err != nil {
		return nil, err
	}
	list := []any{}
	endRound := int64(0)
	totals := map[int64]int64{}
	for _, n := range joyPVPSortedRounds(b) {
		r := b.Rounds[n]
		for c, v := range r.CampScore {
			totals[c] += v
		}
		p := r.Members[actor.ID]
		if p == nil {
			continue
		}
		camps := []any{}
		for c := int64(101); c <= 104; c++ {
			camps = append(camps, map[string]any{"campId": c, "score": r.CampScore[c], "rank": joyCivilPVPCampRank(r.CampScore, c), "totalScore": totals[c], "totalRank": joyCivilPVPCampRank(totals, c)})
		}
		rank := int64(1)
		for _, q := range r.Members {
			if q.SeizeScore > p.SeizeScore {
				rank++
			}
		}
		list = append(list, map[string]any{"round": n, "bestPerformance": joyPVPBest(r, 0), "campBestPerformance": joyPVPBest(r, p.Camp), "campScore": camps, "battleScore": joyPVPBattleScore(p), "score": p.SeizeScore, "rank": rank})
		endRound = n
	}
	if b.Read == nil {
		b.Read = map[int64]int64{}
	}
	if endRound > b.Read[actor.ID] {
		b.Read[actor.ID] = endRound
	}
	if err = writePrivate(world, joyCivilPVPKey(Get(actor, 1061)), b); err != nil {
		return nil, err
	}
	return map[string]any{"endRound": endRound, "endDataList": list}, nil
}

func joyCivilPVPCampRank(scores map[int64]int64, camp int64) int64 {
	rank := int64(1)
	for c := int64(101); c <= 104; c++ {
		if scores[c] > scores[camp] {
			rank++
		}
	}
	return rank
}
