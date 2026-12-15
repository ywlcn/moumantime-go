package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const LycheeSettlementKey = "lychee:settlements"

type LycheeUnionResult struct {
	UnionID int64           `json:"unionId"`
	Group   int64           `json:"group"`
	Leader  int64           `json:"leader"`
	Name    string          `json:"name"`
	Flag    int64           `json:"flag"`
	Rank    int64           `json:"rank"`
	Count   int64           `json:"count"`
	Arrive  bool            `json:"arrive"`
	Members map[int64]int64 `json:"members"`
}
type LycheeRoundResult struct {
	Start    int64                        `json:"start"`
	Round    int64                        `json:"round"`
	Unions   map[int64]*LycheeUnionResult `json:"unions"`
	Personal map[int64]int64              `json:"personal"`
	Claims   map[int64]map[int64]bool     `json:"claims"`
	Worship  map[int64]bool               `json:"worship"`
}
type LycheeSeasonResult struct {
	Start  int64                        `json:"start"`
	Rounds map[int64]*LycheeRoundResult `json:"rounds"`
}
type LycheeSettlements struct {
	Servers map[int64]map[int64]*LycheeSeasonResult `json:"servers"`
}

func ReadLycheeSettlements(world *storage.Role) (*LycheeSettlements, error) {
	v, err := readPrivate[*LycheeSettlements](world, LycheeSettlementKey)
	if v == nil {
		v = &LycheeSettlements{}
	}
	if v.Servers == nil {
		v.Servers = map[int64]map[int64]*LycheeSeasonResult{}
	}
	return v, err
}
func lycheeSeasonResult(v *LycheeSettlements, server, start int64) *LycheeSeasonResult {
	if v.Servers[server] == nil {
		v.Servers[server] = map[int64]*LycheeSeasonResult{}
	}
	r := v.Servers[server][start]
	if r == nil {
		r = &LycheeSeasonResult{Start: start, Rounds: map[int64]*LycheeRoundResult{}}
		v.Servers[server][start] = r
	}
	if r.Rounds == nil {
		r.Rounds = map[int64]*LycheeRoundResult{}
	}
	return r
}

// Archive the last actually opened room before BaseData can replace its season,
// or Room can replace its week. No unplayed intermediate rounds are invented.
func (e *Engine) lycheeSettleElapsed(world, unions *storage.Role, server int64) error {
	rooms, err := ReadLycheeRooms(world)
	if err != nil {
		return err
	}
	room := rooms.Servers[server]
	if room == nil || room.Start <= 0 || e.Sec() < room.Start+e.Config.Constants.N("LYCHEE_FIGHT_TIME") {
		return nil
	}
	seasons, err := ReadLycheeWorld(world)
	if err != nil {
		return err
	}
	season := seasons.Servers[server]
	if season == nil || room.Start < season.StartSec {
		return nil
	}
	ledger, err := ReadLycheeSettlements(world)
	if err != nil {
		return err
	}
	results := lycheeSeasonResult(ledger, server, season.StartSec)
	if results.Rounds[room.Start] != nil {
		return nil
	}
	round := (room.Start-season.StartSec)/(7*86400) + 1
	if round < 1 || round > e.Config.Constants.N("LYCHEE_OPEN_FINAL_ROUND") {
		return Deny("invalid lychee archived round")
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return err
	}
	out := &LycheeRoundResult{Start: room.Start, Round: round, Unions: map[int64]*LycheeUnionResult{}, Personal: map[int64]int64{}, Claims: map[int64]map[int64]bool{}, Worship: map[int64]bool{}}
	groups := map[int64][]*LycheeUnionResult{}
	for id, car := range room.Unions {
		enrolled, g := season.Entrants[id], registry.Guilds[id]
		if enrolled == nil || g == nil || car.LineID == 0 {
			continue
		}
		raceStart := room.Start + e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME")
		atClose, er := e.LycheeCombatLine(world, server, id, car.LineID, car.Exp, raceStart, room.Start+e.Config.Constants.N("LYCHEE_FIGHT_TIME"))
		if er != nil {
			return er
		}
		// The client explicitly displays projected arrival cargo for unfinished
		// teams. Simulate the existing route and committed buffs; never mark a
		// non-arrival as arrived. Speed is bounded below by one distance per second.
		finish, er := e.LycheeCombatLine(world, server, id, car.LineID, car.Exp, raceStart, raceStart+e.Config.Get("LycheeRoute", car.LineID).N("line_length")+1)
		if er != nil {
			return er
		}
		row := &LycheeUnionResult{UnionID: id, Group: enrolled.GroupIndex, Leader: g.Leader, Name: g.Name, Flag: g.Flag, Count: finish["leftLyChee"].(int64), Arrive: atClose["endMs"].(int64) > 0, Members: map[int64]int64{}}
		for member, joined := range enrolled.Members {
			if current, ok := g.Members[member]; ok && current.Joined == joined && joined <= season.StartSec+e.Config.Constants.N("LYCHEE_SIGNUP_TIME") {
				row.Members[member] = joined
			}
		}
		out.Unions[id] = row
		groups[row.Group] = append(groups[row.Group], row)
	}
	for _, rows := range groups {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Count == rows[j].Count {
				return rows[i].UnionID < rows[j].UnionID
			}
			return rows[i].Count > rows[j].Count
		})
		for i, row := range rows {
			row.Rank = int64(i + 1)
		}
	}
	combat, err := ReadLycheeCombat(world)
	if err != nil {
		return err
	}
	if rr := combat.Servers[server]; rr != nil && rr.Start == room.Start {
		for id, p := range rr.Players {
			if p.TotalScore > 0 {
				out.Personal[id] = p.TotalScore
			}
		}
	}
	results.Rounds[room.Start] = out
	return writePrivate(world, LycheeSettlementKey, ledger)
}
func (e *Engine) lycheeRankStates(world *storage.Role, actor *storage.Role, seasonStart, roundStart int64) ([]LycheeRankState, error) {
	ledger, err := ReadLycheeSettlements(world)
	if err != nil {
		return nil, err
	}
	out := []LycheeRankState{{RankType: 1}, {RankType: 3}}
	if season := ledger.Servers[Get(actor, 1061)][seasonStart]; season != nil {
		if round := season.Rounds[roundStart]; round != nil {
			for i := range out {
				out[i].State = round.Claims[actor.ID][out[i].RankType]
			}
		}
	}
	return out, nil
}
