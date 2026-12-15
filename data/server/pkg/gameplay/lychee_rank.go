package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type LycheeConstructionRound struct {
	Start  int64           `json:"start"`
	Counts map[int64]int64 `json:"counts"`
}
type LycheeConstructionWorld struct {
	Servers map[int64]*LycheeConstructionRound `json:"servers"`
}

func readLycheeConstruction(world *storage.Role) (*LycheeConstructionWorld, error) {
	v, err := readPrivate[*LycheeConstructionWorld](world, "lychee:construction")
	if v == nil {
		v = &LycheeConstructionWorld{}
	}
	if v.Servers == nil {
		v.Servers = map[int64]*LycheeConstructionRound{}
	}
	return v, err
}
func (e *Engine) lycheeRecordConstruction(world *storage.Role, server, start, player, priorBasic, gain int64) error {
	v, err := readLycheeConstruction(world)
	if err != nil {
		return err
	}
	rr := v.Servers[server]
	if rr == nil || rr.Start != start {
		rr = &LycheeConstructionRound{Start: start, Counts: map[int64]int64{}}
		v.Servers[server] = rr
	}
	if _, ok := rr.Counts[player]; !ok {
		rr.Counts[player] = priorBasic * e.Config.Constants.N("LYCHEE_BASE_BUILD_DEGREE")
	}
	rr.Counts[player] += gain
	return writePrivate(world, "lychee:construction", v)
}
func (e *Engine) LycheeRankBackendConfigs() []any {
	return []any{
		map[string]any{"key": "CL_LYCHEE_PERSON_RANK_REWARD", "value": "1:1-2147483647;101000=5"},
		map[string]any{"key": "CL_LYCHEE_UNION_RANK_REWARD", "value": "1:1-2147483647;101000=5$0$0"},
		map[string]any{"key": "CL_LYCHEE_FINAL_UNION_RANK_REWARD", "value": "1:1-2147483647;101000=10$0$0"},
	}
}
func (e *Engine) LycheeRank(world, unions, actor *storage.Role, actual []*storage.Role, op string, kind, group, unionID int64) (any, error) {
	base, err := e.LycheeBaseData(world, unions, actor, actual)
	if err != nil {
		return nil, err
	}
	server := Get(actor, 1061)
	seasonStart := base.StageTimeList[0] / 1000
	start := base.StageTimeList[base.Round-1] / 1000
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	enrollment, err := ReadLycheeWorld(world)
	if err != nil {
		return nil, err
	}
	season := enrollment.Servers[server]
	ledger, err := ReadLycheeSettlements(world)
	if err != nil {
		return nil, err
	}
	archive := lycheeSeasonResult(ledger, server, seasonStart)
	settled := archive.Rounds[start]
	roles := map[int64]*storage.Role{}
	for _, r := range actual {
		if Get(r, 1061) == server {
			roles[r.ID] = r
		}
	}
	roles[actor.ID] = actor
	personal := map[int64]int64{}
	total := map[int64]int64{}
	archivedUnions := map[int64]*LycheeUnionResult{}
	archiveTimes := map[int64]int64{}
	for _, rr := range archive.Rounds {
		for id, n := range rr.Personal {
			personal[id] += n
		}
		for id, u := range rr.Unions {
			total[id] += u.Count
			if archivedUnions[id] == nil || rr.Start > archiveTimes[id] {
				archivedUnions[id] = u
				archiveTimes[id] = rr.Start
			}
		}
	}
	if settled == nil {
		combat, er := ReadLycheeCombat(world)
		if er != nil {
			return nil, er
		}
		if rr := combat.Servers[server]; rr != nil && rr.Start == start {
			for id, p := range rr.Players {
				personal[id] += p.TotalScore
			}
		}
	}
	type row struct{ id, value int64 }
	rows := []row{}
	makeRows := func(values map[int64]int64, players bool) {
		for id, value := range values {
			if value <= 0 {
				continue
			}
			if players {
				if roles[id] == nil {
					continue
				}
			} else if registry.Guilds[id] == nil && (kind != 2 || archivedUnions[id] == nil) {
				continue
			}
			rows = append(rows, row{id, value})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].value == rows[j].value {
				return rows[i].id < rows[j].id
			}
			return rows[i].value > rows[j].value
		})
	}
	if op == "getScoreDetail" {
		hasHistory := false
		for _, rr := range archive.Rounds {
			if rr.Unions[unionID] != nil {
				hasHistory = true
				break
			}
		}
		if !hasHistory && (season.Entrants[unionID] == nil || registry.Guilds[unionID] == nil) {
			return nil, Deny("lychee score union unavailable")
		}
		starts := []int64{}
		for when := range archive.Rounds {
			starts = append(starts, when)
		}
		sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })
		list := []any{}
		for _, when := range starts {
			rr := archive.Rounds[when]
			if u := rr.Unions[unionID]; u != nil {
				list = append(list, map[string]any{"round": rr.Round, "rank": u.Rank, "arrive": u.Arrive, "lycheeCnt": u.Count, "score": u.Count})
			}
		}
		return map[string]any{"scoreInfoList": list}, nil
	}
	rewardOpen := e.Sec() >= start+e.Config.Constants.N("LYCHEE_FIGHT_TIME") && e.Sec() < start+3*86400
	if op == "getRankReward" || op == "worship" {
		if !base.HasQualification || !rewardOpen || settled == nil {
			return nil, Deny("lychee settled reward unavailable")
		}
		if settled.Claims == nil {
			settled.Claims = map[int64]map[int64]bool{}
		}
		if settled.Claims[actor.ID] == nil {
			settled.Claims[actor.ID] = map[int64]bool{}
		}
		if settled.Worship == nil {
			settled.Worship = map[int64]bool{}
		}
		amount := int64(0)
		if op == "worship" {
			if settled.Worship[actor.ID] || Get(actor, 4307) == start*1000 {
				return nil, Deny("lychee worship already received")
			}
			var winner *LycheeUnionResult
			for _, u := range settled.Unions {
				if u.Group == base.GroupIndex && u.Rank == 1 {
					winner = u
				}
			}
			if winner == nil || roles[winner.Leader] == nil || winner.Leader == actor.ID {
				return nil, Deny("lychee winner unavailable for worship")
			}
			amount = 1
			settled.Worship[actor.ID] = true
			actor.Set(4307, start*1000)
		} else {
			if kind != 1 && kind != 3 {
				return nil, Deny("unsupported lychee rank reward")
			}
			if settled.Claims[actor.ID][kind] {
				return nil, Deny("lychee rank reward already received")
			}
			if kind == 1 {
				if base.Round != e.Config.Constants.N("LYCHEE_OPEN_FINAL_ROUND") || personal[actor.ID] <= 0 {
					return nil, Deny("lychee final personal reward unavailable")
				}
				amount = 5
			} else {
				u := settled.Unions[base.UnionID]
				g := registry.Guilds[base.UnionID]
				if u == nil || u.Rank <= 0 || g == nil || u.Members[actor.ID] <= 0 || u.Members[actor.ID] != g.Members[actor.ID].Joined {
					return nil, Deny("lychee union reward eligibility changed")
				}
				amount = 5
				if base.Round == e.Config.Constants.N("LYCHEE_OPEN_FINAL_ROUND") {
					amount = 10
				}
			}
			settled.Claims[actor.ID][kind] = true
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, amount); err != nil {
			return nil, err
		}
		return award, writePrivate(world, LycheeSettlementKey, ledger)
	}
	if op != "getRank" || kind < 1 || kind > 6 {
		return nil, Deny("unknown lychee ranking")
	}
	guildRank := kind == 2 || kind == 3 || kind == 5
	switch kind {
	case 1:
		makeRows(personal, true)
	case 2:
		makeRows(total, false)
	case 3:
		if group == 0 {
			group = base.GroupIndex
		}
		if group < 1 || group > base.GroupCnt {
			return nil, Deny("lychee ranking group unavailable")
		}
		if settled != nil {
			for id, u := range settled.Unions {
				if u.Group == group {
					rows = append(rows, row{id, u.Count})
				}
			}
			sort.Slice(rows, func(i, j int) bool { return settled.Unions[rows[i].id].Rank < settled.Unions[rows[j].id].Rank })
		}
	case 4:
		if !base.HasQualification {
			return nil, Deny("lychee construction ranking unavailable")
		}
		values := map[int64]int64{}
		counts, er := readLycheeConstruction(world)
		if er != nil {
			return nil, er
		}
		rooms, er := ReadLycheeRooms(world)
		if er != nil {
			return nil, er
		}
		if rr := rooms.Servers[server]; rr != nil && rr.Start == start {
			if car := rr.Unions[base.UnionID]; car != nil {
				for id, p := range car.Players {
					values[id] = p.DonateCnt * e.Config.Constants.N("LYCHEE_BASE_BUILD_DEGREE")
				}
			}
		}
		if rr := counts.Servers[server]; rr != nil && rr.Start == start {
			for id, n := range rr.Counts {
				if g := registry.ForRole(id); g != nil && g.ID == base.UnionID {
					values[id] = n
				}
			}
		}
		makeRows(values, true)
	case 5:
		for id, en := range season.Entrants {
			if g := registry.Guilds[id]; g != nil {
				value := int64(0)
				for member := range en.Members {
					if r := roles[member]; r != nil {
						value += Get(r, 62099)
					}
				}
				rows = append(rows, row{id, value})
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := registry.Guilds[rows[i].id], registry.Guilds[rows[j].id]
			if a.Created == b.Created {
				return a.ID < b.ID
			}
			return a.Created < b.Created
		})
	case 6:
		if !base.HasQualification {
			return nil, Deny("lychee speed ranking unavailable")
		}
		values := map[int64]int64{}
		boosts, er := ReadLycheeBoosts(world)
		if er != nil {
			return nil, er
		}
		if rr := boosts.Servers[server]; rr != nil && rr.Start == start {
			for id, items := range rr.Counts {
				if g := registry.ForRole(id); g != nil && g.ID == base.UnionID {
					for _, n := range items {
						values[id] += n
					}
				}
			}
		}
		makeRows(values, true)
	}
	list := []any{}
	myRank, myValue := int64(0), int64(0)
	mine := actor.ID
	if guildRank {
		mine = base.UnionID
	}
	for i, r := range rows {
		rank := int64(i + 1)
		if kind == 3 {
			rank = settled.Unions[r.id].Rank
		}
		if r.id == mine {
			myRank, myValue = rank, r.value
		}
		if guildRank {
			g := registry.Guilds[r.id]
			var id, flag int64
			var name string
			if kind == 3 {
				u := settled.Unions[r.id]
				id, name, flag = u.UnionID, u.Name, u.Flag
			} else if kind == 2 && archivedUnions[r.id] != nil {
				u := archivedUnions[r.id]
				id, name, flag = u.UnionID, u.Name, u.Flag
			} else {
				id, name, flag = g.ID, g.Name, g.Flag
			}
			list = append(list, map[string]any{"rank": rank, "score": r.value, "value": strconv.FormatInt(r.value, 10), "baseData": map[string]any{"unionId": id, "name": name, "flag": flag, "serverId": server}})
		} else {
			list = append(list, map[string]any{"rank": rank, "playerId": r.id, "value": strconv.FormatInt(r.value, 10)})
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	return map[string]any{"rankList": string(raw), "myRank": myRank, "myValue": strconv.FormatInt(myValue, 10)}, nil
}
