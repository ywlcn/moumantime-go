package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// Only the actual fight producers append these records. Legacy aggregates have
// no timestamp and deliberately do not become retrospective reward evidence.
type WarRankEvent struct{ At, Union, Role, Score, Kill, Die int64 }
type WarRankEntitlement struct {
	Union, Amount int64
	Claimed       bool
}
type WarRankSettlement struct {
	Round, Tid, Cutoff int64
	Rows               []RankRow
	Members            map[int64]*WarRankEntitlement
}
type WarRankState struct{ Settlements map[string]*WarRankSettlement }

func readWarRankState(r *storage.Role) (*WarRankState, error) {
	v, err := readPrivate[*WarRankState](r, "war:rank-settlements:v1")
	if v == nil {
		v = &WarRankState{}
	}
	if v.Settlements == nil {
		v.Settlements = map[string]*WarRankSettlement{}
	}
	return v, err
}
func warRankOwner(c *WarCityBattle, cutoff int64) int64 {
	owner, at := int64(0), int64(0)
	for _, v := range c.Ownership {
		if v.At > 0 && v.At < cutoff && v.At >= at {
			owner, at = v.Owner, v.At
		}
	}
	if len(c.Ownership) == 0 && c.OccupiedAt > 0 && c.OccupiedAt < cutoff {
		return c.Owner
	}
	return owner
}
func warRankSorted(scores map[int64]int64) []RankRow {
	out := []RankRow{}
	for id, n := range scores {
		if n > 0 {
			out = append(out, RankRow{ID: id, Score: n, Param: "0000"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].ID < out[j].ID
		}
		return out[i].Score > out[j].Score
	})
	for i := range out {
		out[i].Rank = int64(i + 1)
	}
	return out
}
func warRankScores(cities map[int64]*WarCityBattle, round, start, cutoff, tid int64) map[int64]int64 {
	out := map[int64]int64{}
	for _, c := range cities {
		if c.Round != round {
			continue
		}
		for _, ev := range c.RankEvents {
			if ev.At < start || ev.At >= cutoff {
				continue
			}
			id, n := ev.Role, ev.Score
			if tid >= 2101 && tid <= 2103 {
				id = ev.Union
			}
			if tid == 2112 {
				n = ev.Kill
			}
			if tid == 2113 {
				n = ev.Die
			}
			out[id] += n
		}
	}
	return out
}

// Local schedule: three cumulative union checkpoints at days 2/4/6, personal
// score and center occupancy at day 6 of the existing durable seven-day epoch.
// Membership and job are frozen on first settlement delivery, requiring a
// verified join before the cutoff. Later transfers cannot add beneficiaries.
func (e *Engine) WarRankSettlementSync(shared *storage.Role, roles map[string]*storage.Role) error {
	clock, err := readPrivate[WarWorldClock](shared, "war:world-clock")
	if err != nil {
		return err
	}
	if clock.Opened <= 0 {
		return nil
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	st, err := readWarRankState(shared)
	if err != nil {
		return err
	}
	rounds := map[int64]map[int64]*WarCityBattle{}
	for round, cities := range w.Archive {
		rounds[round] = cities
	}
	for id, c := range w.Cities {
		if rounds[c.Round] == nil {
			rounds[c.Round] = map[int64]*WarCityBattle{}
		}
		rounds[c.Round][id] = c
	}
	for round, cities := range rounds {
		if round <= 0 {
			continue
		}
		start := clock.Opened + (round-1)*7*86400
		for _, tid := range []int64{2101, 2102, 2103, 2111, 0} {
			days := int64(6)
			if tid >= 2101 && tid <= 2103 {
				days = (tid - 2100) * 2
			}
			cutoff := start + days*86400
			if e.Sec() < cutoff {
				continue
			}
			key := fmt.Sprintf("%d:%d", round, tid)
			if st.Settlements[key] != nil {
				continue
			}
			snap := &WarRankSettlement{Round: round, Tid: tid, Cutoff: cutoff, Rows: warRankSorted(warRankScores(cities, round, start, cutoff, tid)), Members: map[int64]*WarRankEntitlement{}}
			scores := map[int64]int64{}
			for _, row := range snap.Rows {
				scores[row.ID] = row.Rank
			}
			centerOwner := int64(0)
			if tid == 0 {
				mapID := int64(1)
				if round > 1 {
					mapID = 2
				}
				center := e.Config.Get("WarMap", mapID).N("center_city")
				if c := cities[center]; c != nil {
					centerOwner = warRankOwner(c, cutoff)
				}
			}
			for _, g := range u.Guilds {
				if e.WarUnionQualification(g) != nil {
					continue
				}
				for _, m := range g.Members {
					r := roles[m.Account]
					if r == nil || r.ID != m.ID {
						return ErrUnionParticipants
					}
					if m.Joined <= 0 || m.Joined >= cutoff || Get(r, Key(2004, 5006)) == 0 {
						continue
					}
					amount := int64(0)
					if tid == 0 {
						if g.ID == centerOwner {
							amount = 100000
							if m.Job == 2 || m.Job == 3 {
								amount = 200000
							}
							if m.ID == g.Leader {
								amount = 300000
							}
						}
					} else {
						rank := scores[g.ID]
						if tid == 2111 {
							rank = scores[m.ID]
						}
						if rank > 0 && rank <= 100 {
							amount = 10000
							if rank <= 10 {
								amount = 50000
							}
							if rank == 1 {
								amount = 100000
							}
							if tid != 2111 {
								if m.ID == g.Leader {
									amount *= 3
								} else if m.Job == 2 || m.Job == 3 {
									amount *= 2
								}
							}
						}
					}
					if amount > 0 {
						snap.Members[m.ID] = &WarRankEntitlement{Union: g.ID, Amount: amount}
					}
				}
			}
			st.Settlements[key] = snap
		}
	}
	if err = writePrivate(shared, "war:rank-settlements:v1", st); err != nil {
		return err
	}
	for _, r := range roles {
		if r.Account != shared.Account {
			warRankProject(r, st)
		}
	}
	return nil
}
func warRankProject(r *storage.Role, st *WarRankState) {
	for _, tid := range []int64{2101, 2102, 2103, 2111, 0} {
		value := int64(0)
		for _, snap := range st.Settlements {
			if snap.Tid != tid {
				continue
			}
			if ent := snap.Members[r.ID]; ent != nil && ent.Union == Get(r, 1052) {
				if !ent.Claimed {
					value = 1
					break
				}
				value = 2
			}
		}
		if tid == 0 {
			r.Set(3042, value > 0)
			r.Set(4042, value == 2)
		} else {
			r.Set(Key(2042, tid), value)
		}
	}
}
func (e *Engine) WarRankClaim(shared, r *storage.Role, roles map[string]*storage.Role, tid int64) (*Award, error) {
	if tid != 0 && tid != 2101 && tid != 2102 && tid != 2103 && tid != 2111 {
		return nil, Deny("invalid war reward rank")
	}
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	if err := e.WarRankSettlementSync(shared, roles); err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if g == nil || e.WarUnionQualification(g) != nil {
		return nil, Deny("actual qualified union required")
	}
	st, err := readWarRankState(shared)
	if err != nil {
		return nil, err
	}
	var chosen *WarRankSettlement
	for _, snap := range st.Settlements {
		ent := snap.Members[r.ID]
		if snap.Tid == tid && ent != nil && !ent.Claimed && ent.Union == g.ID && (chosen == nil || snap.Round < chosen.Round) {
			chosen = snap
		}
	}
	if chosen == nil {
		return nil, Deny("no unclaimed settled war reward")
	}
	ent := chosen.Members[r.ID]
	aw := NewAward()
	if err = e.Grant(r, aw, 110365, ent.Amount); err != nil {
		return nil, err
	}
	ent.Claimed = true
	if err = writePrivate(shared, "war:rank-settlements:v1", st); err != nil {
		return nil, err
	}
	warRankProject(r, st)
	return aw, nil
}
func (e *Engine) WarRankView(shared, r *storage.Role, tid, count int64) (*RankResult, error) {
	if Get(r, Key(2004, 5006)) == 0 || count < 0 || count > 200 || !(tid >= 2101 && tid <= 2103 || tid >= 2111 && tid <= 2113) {
		return nil, Deny("invalid war rank query")
	}
	clock, err := readPrivate[WarWorldClock](shared, "war:world-clock")
	if err != nil {
		return nil, err
	}
	if clock.Opened <= 0 {
		return nil, Deny("war clock unavailable")
	}
	round := Get(r, 63041)
	start := clock.Opened + (round-1)*7*86400
	cutoff := start + 6*86400
	if tid >= 2101 && tid <= 2103 {
		cutoff = start + (tid-2100)*2*86400
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	rows := warRankSorted(warRankScores(w.Cities, round, start, min(e.Sec()+1, cutoff), tid))
	st, err := readWarRankState(shared)
	if err != nil {
		return nil, err
	}
	if snap := st.Settlements[fmt.Sprintf("%d:%d", round, tid)]; snap != nil {
		rows = snap.Rows
	}
	id := r.ID
	if tid >= 2101 && tid <= 2103 {
		id = Get(r, 1052)
	}
	out := &RankResult{List: []RankRow{}}
	for _, v := range rows {
		if v.ID == id {
			out.MyRank, out.MyValue = v.Rank, v.Score
		}
		if int64(len(out.List)) < count {
			out.List = append(out.List, v)
		}
	}
	return out, nil
}
