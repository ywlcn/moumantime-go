package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const LycheeWorldKey = "lychee:seasons"

type LycheeEntrant struct {
	UnionID    int64           `json:"unionId"`
	GroupIndex int64           `json:"groupIndex"`
	LineID     int64           `json:"lineId"`
	Registered int64           `json:"registered"`
	Members    map[int64]int64 `json:"members"`
}
type LycheeSeason struct {
	StartSec int64                    `json:"startSec"`
	Entrants map[int64]*LycheeEntrant `json:"entrants"`
}
type LycheeWorld struct {
	Servers map[int64]*LycheeSeason `json:"servers"`
}
type LycheeRankState struct {
	RankType int64 `json:"rankType" msgpack:"rankType"`
	State    bool  `json:"state" msgpack:"state"`
}
type LycheeBase struct {
	UnionID          int64             `json:"unionId" msgpack:"unionId"`
	Pos              int64             `json:"pos" msgpack:"pos"`
	HasQualification bool              `json:"hasQualification" msgpack:"hasQualification"`
	RankStateList    []LycheeRankState `json:"rankStateList" msgpack:"rankStateList"`
	Round            int64             `json:"round" msgpack:"round"`
	Venue            int64             `json:"venue" msgpack:"venue"`
	GroupCnt         int64             `json:"groupCnt" msgpack:"groupCnt"`
	GroupIndex       int64             `json:"groupIndex" msgpack:"groupIndex"`
	LineID           int64             `json:"lineId" msgpack:"lineId"`
	StageTimeList    []int64           `json:"stageTimeList" msgpack:"stageTimeList"`
}

// Four actual configured weekly rounds, anchored to Monday1970-01-05 in UTC+8.
// Deployment season/match rules are absent; this deterministic local calendar
// makes the advertised original four-round schedule real and reproducible.
func (e *Engine) lycheeCalendar() (start int64, round int64, times []int64) {
	day := (e.Sec() + 28800) / 86400
	monday := day - (day+3)%7
	if monday == day {
		monday -= 7
	} // Native Monday is the previous Saturday's reward day.
	weeks := (monday - 4) / 7
	rounds := max(int64(1), e.Config.Constants.N("LYCHEE_OPEN_FINAL_ROUND"))
	round = (weeks%rounds+rounds)%rounds + 1
	saturday := monday + 5
	start = (saturday-(round-1)*7)*86400 - 28800
	times = []int64{}
	for i := int64(0); i < rounds; i++ {
		times = append(times, (start+i*7*86400)*1000)
	}
	return
}

func ReadLycheeWorld(shared *storage.Role) (*LycheeWorld, error) {
	world, err := readPrivate[*LycheeWorld](shared, LycheeWorldKey)
	if world == nil {
		world = &LycheeWorld{Servers: map[int64]*LycheeSeason{}}
	}
	if world.Servers == nil {
		world.Servers = map[int64]*LycheeSeason{}
	}
	return world, err
}

func (e *Engine) LycheeBaseData(shared, unions, actor *storage.Role, actualRoles []*storage.Role) (LycheeBase, error) {
	out := LycheeBase{Venue: 1, RankStateList: []LycheeRankState{}, StageTimeList: []int64{}}
	if Get(actor, Key(2004, 6140)) == 0 {
		return out, Deny("lychee module unavailable")
	}
	if er := e.lycheeSettleElapsed(shared, unions, Get(actor, 1061)); er != nil {
		return out, er
	}
	start, round, times := e.lycheeCalendar()
	out.Round = round
	out.StageTimeList = times
	capacity := len(e.Config.Constants.A("LYCHEE_SELECT_TIME"))
	if capacity <= 0 {
		return out, Deny("lychee capacity configuration unavailable")
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return out, err
	}
	world, err := ReadLycheeWorld(shared)
	if err != nil {
		return out, err
	}
	server := Get(actor, 1061)
	season := world.Servers[server]
	if season == nil || season.StartSec != start {
		season = &LycheeSeason{StartSec: start, Entrants: map[int64]*LycheeEntrant{}}
		world.Servers[server] = season
	}
	if season.Entrants == nil {
		season.Entrants = map[int64]*LycheeEntrant{}
	}
	roles := map[int64]*storage.Role{}
	for _, r := range actualRoles {
		roles[r.ID] = r
	}
	roles[actor.ID] = actor
	candidates := []*UnionData{}
	// The source client has no explicit signup request. Local enrollment is
	// automatic for real unions and real members that existed by signup close.
	// Only the actor's server participates; no placeholder unions are introduced.
	deadline := start + e.Config.Constants.N("LYCHEE_SIGNUP_TIME")
	for _, g := range registry.Guilds {
		leader := roles[g.Leader]
		if leader == nil || Get(leader, 1061) != server || len(g.Members) == 0 || g.Created > deadline {
			continue
		}
		eligible := false
		for id, member := range g.Members {
			r := roles[id]
			if r != nil && Get(r, 1061) == server && member.Joined <= deadline {
				eligible = true
				break
			}
		}
		if !eligible {
			continue
		}
		candidates = append(candidates, g)
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Created == candidates[j].Created {
			return candidates[i].ID < candidates[j].ID
		}
		return candidates[i].Created < candidates[j].Created
	})
	for _, g := range candidates {
		entrant := season.Entrants[g.ID]
		if entrant == nil {
			entrant = &LycheeEntrant{UnionID: g.ID, GroupIndex: int64(len(season.Entrants)/capacity) + 1, Registered: e.Sec(), Members: map[int64]int64{}}
			season.Entrants[g.ID] = entrant
		}
		if entrant.Members == nil {
			entrant.Members = map[int64]int64{}
		}
		for id, member := range g.Members {
			r := roles[id]
			if r == nil || Get(r, 1061) != server || member.Joined > deadline {
				continue
			}
			entrant.Members[id] = member.Joined
		}
	}
	if guild := registry.ForRole(actor.ID); guild != nil {
		out.UnionID = guild.ID
		out.Pos = guild.Members[actor.ID].Job
		if entrant := season.Entrants[guild.ID]; entrant != nil {
			if joined, ok := entrant.Members[actor.ID]; ok && joined == guild.Members[actor.ID].Joined && joined <= deadline {
				out.HasQualification = true
				out.GroupIndex = entrant.GroupIndex
				rooms, er := ReadLycheeRooms(shared)
				if er != nil {
					return out, er
				}
				if rr := rooms.Servers[server]; rr != nil && rr.Start == times[round-1]/1000 {
					if mine := rr.Unions[guild.ID]; mine != nil {
						out.LineID = mine.LineID
					}
				}
			}
		}
	}
	out.GroupCnt = int64((len(season.Entrants) + capacity - 1) / capacity)
	if len(world.Servers) > 1000 {
		return out, Deny("lychee server ledger capacity exceeded")
	}
	out.RankStateList, err = e.lycheeRankStates(shared, actor, start, times[round-1]/1000)
	if err != nil {
		return out, err
	}
	return out, writePrivate(shared, LycheeWorldKey, world)
}
