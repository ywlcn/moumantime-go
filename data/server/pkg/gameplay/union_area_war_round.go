package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

type UnionAreaWarRoundResult struct {
	Round, Group, Union, Rank, Score, Level, Goods int64
	Finalist                                       bool
}
type UnionAreaWarRounds struct {
	Period, ServerID int64
	Locked, Settled  map[int64]bool
	Results          map[int64][]UnionAreaWarRoundResult
}

// Local construction contest schedule. It does not implement client attack combat.
func (e *Engine) unionAreaWarStage() (round, state int64) {
	p, end, _ := e.activityPeriod()
	n := e.Sec()
	if n < p+86400 {
		return 0, 0
	}
	if n >= end {
		return 0, 4
	}
	r := (n-p-86400)/(40*3600) + 1
	elapsed := (n - p - 86400) % (40 * 3600)
	s := int64(1)
	if elapsed >= 24*3600 {
		s = 2
	}
	if elapsed >= 25*3600 {
		s = 3
	}
	return r, s
}
func (e *Engine) unionAreaWarAdvanceRound(shared *storage.Role, w *UnionAreaWarWorld, players map[string]*storage.Role) (*UnionAreaWarRounds, error) {
	key := fmt.Sprintf("union-area-war:rounds:%d", w.ServerID)
	state, err := readPrivate[*UnionAreaWarRounds](shared, key)
	if err != nil {
		return nil, err
	}
	if state == nil || state.Period != w.Period {
		state = &UnionAreaWarRounds{Period: w.Period, ServerID: w.ServerID, Locked: map[int64]bool{}, Settled: map[int64]bool{}, Results: map[int64][]UnionAreaWarRoundResult{}}
	}
	if w.Frozen == 0 {
		return state, nil
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	cities := map[int64]*UnionAreaWarCity{}
	groups := map[int64]int64{}
	for i := range w.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		entry := &w.Entries[i]
		g := unions.Guilds[entry.Union]
		if g == nil {
			continue
		}
		city, er := e.unionAreaWarEnsureCity(shared, w, players, g, entry)
		if er != nil {
			return nil, er
		}
		cities[g.ID] = city
		groups[g.ID] = int64(i/7 + 1)
	}
	changed := false
	for round := int64(1); round <= 3; round++ {
		start := w.Period + 86400 + (round-1)*40*3600
		if e.Sec() >= start+24*3600 && !state.Locked[round] {
			rows := []UnionAreaWarRoundResult{}
			for id, c := range cities {
				if round == 3 && !c.Up {
					continue
				}
				if c.Exp > 9007199254740991-c.GoodNum {
					return nil, Deny("territory round score overflow")
				}
				rows = append(rows, UnionAreaWarRoundResult{Round: round, Group: groups[id], Union: id, Score: c.Exp + c.GoodNum, Level: c.Level, Goods: c.GoodNum})
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Group != rows[j].Group {
					return rows[i].Group < rows[j].Group
				}
				if rows[i].Score != rows[j].Score {
					return rows[i].Score > rows[j].Score
				}
				return rows[i].Union < rows[j].Union
			})
			ranks := map[int64]int64{}
			for i := range rows {
				r := &rows[i]
				ranks[r.Group]++
				r.Rank = ranks[r.Group]
				c := cities[r.Union]
				c.LockLevel = c.Level
				c.LockDonateRank = 0
				if c.GoodNum > 0 {
					c.LockDonateRank = 1
					for otherID, other := range cities {
						if otherID != r.Union && (other.GoodNum > c.GoodNum || other.GoodNum == c.GoodNum && otherID < r.Union) {
							c.LockDonateRank++
						}
					}
				}
				// This phase locks construction strength without healing existing damage.
				mult := int64(1000) + (c.Level-1)*100
				hp := c.BasicHP/1000*mult + c.BasicHP%1000*mult/1000
				if hp > 9007199254740991 {
					return nil, Deny("territory locked HP overflow")
				}
				c.HP = hp
				c.CurHP = min(c.CurHP, c.HP)
			}
			state.Results[round] = rows
			state.Locked[round] = true
			changed = true
		}
		if e.Sec() >= start+40*3600 && !state.Settled[round] {
			if !state.Locked[round] {
				return nil, Deny("territory round lock missing")
			}
			rows := state.Results[round]
			for i := range rows {
				rows[i].Finalist = rows[i].Rank <= 4
				if round == 2 {
					if c := cities[rows[i].Union]; c != nil {
						c.Up = rows[i].Finalist
					}
				}
			}
			state.Results[round] = rows
			state.Settled[round] = true
			changed = true
		}
	}
	if changed {
		for id, c := range cities {
			if err = writePrivate(shared, fmt.Sprintf("union-area-war:city:%d:%d", w.ServerID, id), c); err != nil {
				return nil, err
			}
		}
		if err = writePrivate(shared, key, state); err != nil {
			return nil, err
		}
	}
	return state, nil
}
func (e *Engine) unionAreaWarBuildStageAllowed(city *UnionAreaWarCity) bool {
	r, s := e.unionAreaWarStage()
	return r > 0 && (r < 3 || city.Up && s == 1)
}
