package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
)

// The bootstrap end condition and all fourteen first-capture awards total 5600.
const joyPVPScoreLimit int64 = 5600

func joyPVPEndRound(r *JoyLifePVPRound, now int64) {
	if !r.Ended {
		r.Ended, r.EndMS = true, now
	}
}

func joyPVPScoreNotice(r *JoyLifePVPRound, camp, before, now int64) {
	remaining := joyPVPScoreLimit - r.CampScore[camp]
	if remaining <= 0 {
		return
	}
	step := int64(0)
	for i, distance := range []int64{1000, 500, 200} {
		if remaining <= distance && joyPVPScoreLimit-before > distance {
			step = int64(i + 1)
		}
	}
	if r.ScoreNoticeStep == nil {
		r.ScoreNoticeStep = map[int64]int64{}
	}
	if step > r.ScoreNoticeStep[camp] {
		r.ScoreNoticeStep[camp] = step
		joyPVPAppendNotice(r, now, 14, camp, fmt.Sprint(remaining), nil, nil)
	}
}

// Split at lease expiry and actual capture times, so a delayed timer cannot
// award a later capture after a different camp already ended the battle.
func joyPVPAdvanceTerritories(r *JoyLifePVPRound, m *JoyLifeMountWorld, now int64, config func(int64) gameconfig.Row) error {
	if r.Ended {
		return nil
	}
	for _, score := range r.CampScore {
		if score >= joyPVPScoreLimit {
			joyPVPEndRound(r, now)
			return nil
		}
	}
	if r.Territories == nil {
		r.Territories = map[int64]*JoyLifePVPTerritory{}
	}
	if r.CampScore == nil {
		r.CampScore = map[int64]int64{}
	}
	if r.SeizeMS == 0 {
		r.SeizeMS = now
	}
	if now < r.SeizeMS {
		return Deny("pvp occupation clock moved backwards")
	}
	r.Eligible = map[int64]bool{}
	for id, p := range r.Members {
		q := m.Members[id]
		r.Eligible[id] = q != nil && q.Rank >= 1 && q.Rank <= 100 && q.Sect == p.Camp
	}
	cursor := r.SeizeMS
	for cursor < now && !r.Ended {
		end := now
		for _, p := range r.Members {
			expiry := p.LastMS + 30000
			if expiry > cursor && expiry < end {
				end = expiry
			}
		}
		for place := int64(5); place <= 18; place++ {
			land := r.Territories[place]
			if land == nil {
				land = &JoyLifePVPTerritory{}
				r.Territories[place] = land
			}
			if land.Progress == nil {
				land.Progress = map[int64]int64{}
			}
			if land.Awarded == nil {
				land.Awarded = map[int64]bool{}
			}
			leader := joyPVPLeader(joyPVPOccupants(r, m, place, cursor))
			if leader != 0 && leader != land.Owner {
				end = min(end, cursor+max(int64(1), 60000-land.Progress[leader]))
			}
		}
		for place := int64(5); place <= 18; place++ {
			land := r.Territories[place]
			joyPVPHoldNotice(r, land, place, end)
			counts := joyPVPOccupants(r, m, place, cursor)
			leader := joyPVPLeader(counts)
			if leader == 0 || leader == land.Owner {
				continue
			}
			land.Progress[leader] += end - cursor
			if land.Progress[leader] < 60000 {
				continue
			}
			row := config(place)
			if row == nil || row.N("type") != 5 || row.N("seizeScore") <= 0 {
				return Deny("pvp territory config unavailable")
			}
			oldOwner := land.Owner
			land.Owner, land.CapturedMS, land.HoldNoticeStep = leader, end, 0
			land.Progress = map[int64]int64{}
			joyPVPAppendNotice(r, end, 6, leader, fmt.Sprint(place), nil, nil)
			if oldOwner > 0 {
				joyPVPAppendNotice(r, end, 12, oldOwner, fmt.Sprintf("%d#%d", place, leader), nil, nil)
			}
			award := int64(0)
			if !land.Awarded[leader] {
				before := r.CampScore[leader]
				award = min(row.N("seizeScore"), max(int64(0), joyPVPScoreLimit-before))
				land.Awarded[leader] = true
				r.CampScore[leader] += award
				joyPVPScoreNotice(r, leader, before, end)
			}
			ids := counts[leader]
			for i, id := range ids {
				p := r.Members[id]
				p.Seizes++
				p.LifeSeizes++
				share := award / int64(len(ids))
				if int64(i) < award%int64(len(ids)) {
					share++
				}
				p.SeizeScore += share
				p.LifeSeizeScore += share
				joyPVPSeizeNotice(r, p, end, share)
			}
		}
		// Captures at exactly the same instant are all real outcomes. Nothing
		// after that instant is allowed to change this round's result.
		for _, score := range r.CampScore {
			if score >= joyPVPScoreLimit {
				joyPVPEndRound(r, end)
			}
		}
		cursor = end
	}
	r.SeizeMS = cursor
	return nil
}
