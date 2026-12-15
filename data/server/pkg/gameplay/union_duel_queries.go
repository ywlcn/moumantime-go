package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const unionDuelQueryKey = "union-duel:standings:862"

// UnionDuelStandings is the authoritative scheduler/ranker output, not a
// client-uploaded result. Win points and selected heroes cannot be recovered
// from presentation tables, so a query never guesses or creates them.
type UnionDuelStandings struct {
	Begin, ActivityCount int64
	Groups               map[int64]UnionDuelGroup
}
type UnionDuelGroup struct {
	Servers        []int64
	Unions         map[int64]UnionDuelStanding
	Winner, Leader int64
	DayWinners     []int64 // original consumer indexes from zero
}
type UnionDuelStanding struct {
	Name                    string
	Flag, Server, Exp       int64
	TotalScoreOfCompetition int64 // cumulative victory points, NOT development sum
	CurrentGoodManID        int64
	ExcellentPlayerID       []int64 // original day-indexed snapshot
}

func (e *Engine) UnionDuelQuery(w, r *storage.Role, op string) (any, error) {
	l, err := e.unionDuelLedger(w, r, op == "applyRankDetail")
	if err != nil {
		return nil, err
	}
	p, err := readPrivate[UnionDuelStandings](w, unionDuelQueryKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != l.Begin || p.ActivityCount <= 0 || len(p.Groups) == 0 {
		return nil, Deny("union duel standings unavailable")
	}
	own := l.Members[r.ID]
	var group UnionDuelGroup
	var gid int64
	for id, g := range p.Groups {
		if _, ok := g.Unions[own.Union]; ok {
			if gid != 0 {
				return nil, Deny("ambiguous union duel group")
			}
			gid, group = id, g
		}
	}
	if gid <= 0 || len(group.Servers) == 0 {
		return nil, Deny("union duel group unavailable")
	}
	servers := map[int64]bool{}
	for _, id := range group.Servers {
		if id <= 0 || servers[id] {
			return nil, Deny("invalid union duel server group")
		}
		servers[id] = true
	}
	if !servers[l.Server] {
		return nil, Deny("union duel server outside group")
	}
	ids := make([]int64, 0, len(group.Unions))
	players := map[int64][]int64{}
	for id, u := range group.Unions {
		if id <= 0 || u.Name == "" || u.Flag <= 0 || !servers[u.Server] || u.Exp < 0 || u.TotalScoreOfCompetition < 0 {
			return nil, Deny("invalid union duel standing")
		}
		ids = append(ids, id)
		players[id] = []int64{}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for rid, m := range l.Members {
		if _, ok := group.Unions[m.Union]; ok {
			if rid <= 0 || m.Account == "" {
				return nil, Deny("invalid union duel member")
			}
			players[m.Union] = append(players[m.Union], rid)
		}
	}
	for _, id := range ids {
		sort.Slice(players[id], func(i, j int) bool { return players[id][i] < players[id][j] })
		if len(players[id]) == 0 {
			return nil, Deny("union duel group roster unavailable")
		}
	}
	memberOf := func(rid, union int64) bool { m, ok := l.Members[rid]; return ok && m.Union == union }
	switch op {
	case "applyRankDetail":
		unions, members := []any{}, []any{}
		for _, id := range ids {
			u := group.Unions[id]
			unions = append(unions, map[string]any{"unionId": id, "unionName": u.Name, "serverId": u.Server})
			for _, rid := range players[id] {
				if l.Members[rid].Job <= 0 {
					return nil, Deny("union duel frozen member position unavailable")
				}
				members = append(members, map[string]any{"playerId": rid, "pos": l.Members[rid].Job})
			}
		}
		return map[string]any{"groupId": gid, "activityCnt": p.ActivityCount, "serverList": group.Servers, "unionInfoList": unions, "joinMemberList": members, "myUnionId": own.Union, "unionExp": group.Unions[own.Union].Exp}, nil
	case "groupRank":
		if own.Enemy <= 0 || len(group.Unions) != 2 || len(group.DayWinners) != len(l.Days) {
			return nil, Deny("union duel matched standings unavailable")
		}
		if _, ok := group.Unions[own.Enemy]; !ok {
			return nil, Deny("union duel opponent outside group")
		}
		for _, id := range ids {
			for _, rid := range players[id] {
				m := l.Members[rid]
				if m.Enemy <= 0 || m.Enemy == id {
					return nil, Deny("invalid union duel opponent roster")
				}
				if _, ok := group.Unions[m.Enemy]; !ok {
					return nil, Deny("invalid union duel opponent roster")
				}
			}
		}
		validWinner := func(id int64) bool {
			if id == 0 {
				return true
			}
			_, ok := group.Unions[id]
			return ok
		}
		if !validWinner(group.Winner) {
			return nil, Deny("invalid union duel winner")
		}
		if group.Winner != 0 && e.Sec() < l.End {
			return nil, Deny("union duel final winner before close")
		}
		if e.Sec() >= l.End && group.Winner == 0 {
			return nil, Deny("union duel final result unavailable")
		}
		for i, id := range group.DayWinners {
			if !validWinner(id) || (id != 0 && (!l.Days[i].Settled || e.Sec() < l.Days[i].End)) {
				return nil, Deny("unsettled union duel day winner")
			}
			if e.Sec() >= l.Days[i].End && id == 0 {
				return nil, Deny("union duel daily result unavailable")
			}
		}
		if group.Leader != 0 {
			m, ok := l.Members[group.Leader]
			if !ok {
				return nil, Deny("invalid union duel leader")
			}
			if _, ok = group.Unions[m.Union]; !ok {
				return nil, Deny("invalid union duel leader")
			}
		}
		day := 0
		for i, d := range l.Days {
			if e.Sec() >= d.Begin {
				day = i
			}
		}
		info := map[string]any{}
		for _, id := range ids {
			u := group.Unions[id]
			if len(u.ExcellentPlayerID) != len(l.Days) || (u.CurrentGoodManID != 0 && !memberOf(u.CurrentGoodManID, id)) {
				return nil, Deny("union duel hero standings unavailable")
			}
			for _, rid := range u.ExcellentPlayerID {
				if rid != 0 && !memberOf(rid, id) {
					return nil, Deny("invalid union duel daily hero")
				}
			}
			score := l.Days[day].UnionScores[id]
			if score < 0 {
				return nil, Deny("invalid union duel score")
			}
			info[strconv.FormatInt(id, 10)] = map[string]any{"unionName": u.Name, "flag": u.Flag, "playerIds": players[id], "totalScoreOfCompetition": u.TotalScoreOfCompetition, "duelScore": score, "currentGoodManId": u.CurrentGoodManID, "excellentPlayerId": u.ExcellentPlayerID}
		}
		return map[string]any{"unionId2Info": info, "winUnionId": group.Winner, "winUnionIdList": group.DayWinners, "leaderId": group.Leader}, nil
	default:
		return nil, Deny("unsupported union duel standings query")
	}
}
