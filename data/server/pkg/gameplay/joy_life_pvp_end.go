package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Display day returns the previously saved user snapshot without restarting
// meditation, granting energy, or inventing an unplayed participant.
func (e *Engine) joyLifeDisplayUserData(actor *storage.Role, period int64) (any, error) {
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != period {
		return nil, Deny("no joy life participation in this period")
	}
	if err := e.JoyLifeActivityUIProject(actor); err != nil {
		return nil, err
	}
	data := e.joyLifeUserData(p)
	data["lockUnionId"] = Get(actor, 1052)
	energy, err := readPrivate[*JoyLifeEnergy](actor, "joy-life:energy:v1")
	if err != nil {
		return nil, err
	}
	if energy != nil && energy.Period == period {
		data["luckPoint"], data["lastEnergyRecTime"] = energy.Luck, energy.Anchor*1000
	}
	return map[string]any{"userData": data}, nil
}

// Only the last committed lease and qualification snapshot may accrue across a
// day boundary. Legacy rounds without a snapshot retain their committed scores.
func (e *Engine) joyPVPFinalize(b *JoyLifePVPBook) error {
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
			if err := e.joyPVPAdvance(r, historical, cutoff); err != nil {
				return err
			}
		}
		joyPVPEndRound(r, cutoff)
	}
	return nil
}

func joyPVPSortedRounds(b *JoyLifePVPBook) []int64 {
	out := []int64{}
	for n, r := range b.Rounds {
		if r.Ended {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
func joyPVPBattleScore(p *JoyLifePVPParticipant) map[string]any {
	return map[string]any{"kill": p.Kills, "killScore": int64(0), "seize": p.Seizes, "seizeScore": p.SeizeScore}
}
func joyPVPBest(r *JoyLifePVPRound, camp int64) map[string]any {
	var kill, seize *JoyLifePVPParticipant
	for _, p := range r.Members {
		if camp != 0 && p.Camp != camp {
			continue
		}
		if kill == nil || p.Kills > kill.Kills || p.Kills == kill.Kills && p.ID < kill.ID {
			kill = p
		}
		if seize == nil || p.Seizes > seize.Seizes || p.Seizes == seize.Seizes && p.ID < seize.ID {
			seize = p
		}
	}
	row := func(p *JoyLifePVPParticipant) any {
		if p == nil {
			return nil
		}
		return map[string]any{"userId": p.ID, "campId": p.Camp, "score": joyPVPBattleScore(p)}
	}
	return map[string]any{"kill": row(kill), "seize": row(seize)}
}
func joyPVPCampRank(scores map[int64]int64, camp int64) int64 {
	rank := int64(1)
	for c := int64(1); c <= 4; c++ {
		if scores[c] > scores[camp] {
			rank++
		}
	}
	return rank
}

func (e *Engine) JoyLifePVPEndPending(world, actor *storage.Role) (bool, error) {
	b, err := e.joyPVPBook(world, Get(actor, 1061))
	if err != nil {
		return false, err
	}
	if err = e.joyPVPFinalize(b); err != nil {
		return false, err
	}
	pending := false
	for n, r := range b.Rounds {
		if r.Ended && n > b.Read[actor.ID] && r.Members[actor.ID] != nil {
			pending = true
		}
	}
	return pending, writePrivate(world, joyPVPKey(Get(actor, 1061)), b)
}

func (e *Engine) JoyLifePVPEnd(world, actor *storage.Role, activity int64) (any, error) {
	if activity != 814 || !e.JoyLifePublished(actor) {
		return nil, Deny("joy life end summary locked")
	}
	b, err := e.joyPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	if err = e.joyPVPFinalize(b); err != nil {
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
		for c := int64(1); c <= 4; c++ {
			camps = append(camps, map[string]any{"campId": c, "score": r.CampScore[c], "rank": joyPVPCampRank(r.CampScore, c), "totalScore": totals[c], "totalRank": joyPVPCampRank(totals, c)})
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
	if err = writePrivate(world, joyPVPKey(Get(actor, 1061)), b); err != nil {
		return nil, err
	}
	return map[string]any{"endRound": endRound, "endDataList": list}, nil
}
