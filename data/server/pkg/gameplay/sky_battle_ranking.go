package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type SkyBattleRankClaims struct {
	Period  int64
	Claimed map[int64]bool
}

// Rank rewards are a local missing-liveops rule, separate from automatic room coins.
func skyBattlePointTiers() []any {
	rows := []any{}
	for _, t := range specialActivities.RankTiers["SkyPoint"] {
		rows = append(rows, map[string]any{"zoneId": 1, "minScore": t[0], "reward": fmt.Sprintf("101000=%d", t[2])})
	}
	return rows
}
func skyBattleRankConfigs() []any {
	rows := []any{}
	for _, v := range specialActivities.RankTiers["SkyFinal"] {
		rows = append(rows, map[string]any{"activityId": 805, "id": v[0], "type": 2311, "title": "凌云之巅", "desc": "", "rewards": fmt.Sprintf("101000=%d", v[2]), "masterRewards": "", "params": fmt.Sprintf("%d|%d|1|0", v[0], v[1])})
	}
	return rows
}
func (e *Engine) skyBattleRankEntries(world *storage.Role, tid int64) ([]SkyBattleRoomTeam, error) {
	start, _, _ := e.activityPeriod()
	out := []SkyBattleRoomTeam{}
	key := skyBattleRoomKey
	settleKey := skyBattleSettleKey
	finished := e.skyBattlePointsFinished()
	if tid == 2311 {
		key = skyBattleFinalRoomKey
		settleKey = skyBattleFinalSettlementKey
		finished = e.skyBattleFinalFinished()
	}
	frozen, err := readPrivate[*SkyBattleSettlement](world, settleKey)
	if err != nil {
		return nil, err
	}
	var rooms []SkyBattleRoom
	if frozen != nil && frozen.Period == start {
		rooms = frozen.Rooms
	} else {
		book, er := readPrivate[*SkyBattleRoomBook](world, key)
		if er != nil {
			return nil, er
		}
		if tid == 2311 && (book == nil || book.Period != start) && e.skyBattleFinalActive() {
			points, er := readPrivate[*SkyBattleRoomBook](world, skyBattleRoomKey)
			if er != nil {
				return nil, er
			}
			if points != nil && points.Period == start && len(points.Rooms) > 0 {
				book, er = e.skyBattleFinalRooms(world)
				if er != nil {
					return nil, er
				}
			}
		}
		if book == nil || book.Period != start {
			return out, nil
		}
		rooms = book.Rooms
		if tid == 2311 && finished && len(rooms) > 0 {
			frozen, err = e.skyBattleFinalFreeze(world)
			if err != nil {
				return nil, err
			}
			rooms = frozen.Rooms
		}
	}
	for _, room := range rooms {
		ranks := skyBattleRoomRanks(&room)
		for _, entry := range room.Teams {
			if len(entry.Team.Members) == 0 {
				continue
			}
			if frozen == nil || frozen.Period != start {
				entry.Rank = ranks[entry.Team.ID]
				entry.Score = max(int64(1), 9-entry.Rank)
			}
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if tid == 2310 && a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Floor != b.Floor {
			return a.Floor > b.Floor
		}
		if a.ReachSeconds != b.ReachSeconds {
			return a.ReachSeconds < b.ReachSeconds
		}
		return a.Team.ID < b.Team.ID
	})
	if finished && (frozen == nil || frozen.Period != start) && len(rooms) > 0 {
		copyRooms := []SkyBattleRoom{}
		for _, room := range rooms {
			cr := SkyBattleRoom{ID: room.ID, Teams: []SkyBattleRoomTeam{}}
			for _, old := range room.Teams {
				for _, entry := range out {
					if old.Team.ID == entry.Team.ID {
						cr.Teams = append(cr.Teams, entry)
					}
				}
			}
			copyRooms = append(copyRooms, cr)
		}
		if er := writePrivate(world, settleKey, &SkyBattleSettlement{Period: start, Rooms: copyRooms}); er != nil {
			return nil, er
		}
	}
	return out, nil
}
func (e *Engine) SkyBattleRank(world, actor *storage.Role, op string, tid, zone int64) (any, error) {
	if !e.SkyBattlePublished(actor) || tid != 2310 && tid != 2311 || zone < 0 || zone > 1 {
		return nil, Deny("invalid sky rank scope")
	}
	entries, err := e.skyBattleRankEntries(world, tid)
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	claims, err := readPrivate[*SkyBattleRankClaims](actor, "sky-battle:rank-claims:v1")
	if err != nil {
		return nil, err
	}
	if claims == nil || claims.Period != start {
		claims = &SkyBattleRankClaims{Period: start, Claimed: map[int64]bool{}}
	}
	if claims.Claimed == nil {
		claims.Claimed = map[int64]bool{}
	}
	rows := []map[string]any{}
	myRank, myScore := int64(0), int64(0)
	for i, entry := range entries {
		rank := int64(i + 1)
		row := skyBattleTeamView(&entry.Team, false)
		power := int64(0)
		members := []any{}
		for j, m := range entry.Team.Members {
			power += m.FormationPower
			members = append(members, map[string]any{"playerId": m.PlayerID, "formationPower": m.FormationPower, "position": j + 1})
		}
		row["members"] = members
		row["fightValue"] = power
		row["rank"] = rank
		row["value"] = fmt.Sprint(entry.Score)
		row["score"] = entry.Score
		row["floor"] = entry.Floor
		rows = append(rows, row)
		for _, member := range entry.Team.Members {
			if member.PlayerID == actor.ID && member.Account == actor.Account {
				myRank, myScore = rank, entry.Score
			}
		}
	}
	param := "8"
	switch op {
	case "rankState":
		return map[string]any{"myRank": myRank, "myValue": fmt.Sprint(myScore), "reward": claims.Claimed[tid], "param": param}, nil
	case "getRank":
		return map[string]any{"list": rows, "myRank": myRank, "myValue": myScore}, nil
	case "list":
		raw, er := json.Marshal(map[string]any{"rankInfo": rows})
		if er != nil {
			return nil, er
		}
		return map[string]any{"rankMsg": map[string]any{"rankList": string(raw), "myRank": myRank, "myValue": fmt.Sprint(myScore), "param": param}}, nil
	case "getRankReward", "getCommonRankReward":
		delay := e.Config.Constants.N("ACTIVITY_SETTLE_TIME")
		if e.Sec() < start+5*86400+delay || myRank == 0 || claims.Claimed[tid] {
			return nil, Deny("sky rank reward unavailable")
		}
		amount := specialRankAmount("SkyFinal", myRank)
		if tid == 2310 {
			amount = specialRankAmount("SkyPoint", myScore)
		}
		if amount == 0 {
			return nil, Deny("sky rank reward absent")
		}
		a := NewAward()
		if err = e.Grant(actor, a, 101000, amount); err != nil {
			return nil, err
		}
		claims.Claimed[tid] = true
		if err = writePrivate(actor, "sky-battle:rank-claims:v1", claims); err != nil {
			return nil, err
		}
		actor.Set(Key(2017, 805*10000+tid), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": a, "myRank": myRank}, nil
		}
		return a, nil
	}
	return nil, Deny("unknown sky rank operation")
}
func SkyBattleRankZone(v any) (int64, bool) {
	if v == nil {
		return 0, true
	}
	if s, ok := v.(string); ok {
		n, er := strconv.ParseInt(s, 10, 64)
		return n, er == nil && n >= 0 && n <= 1
	}
	n, ok := activityNumber(v)
	return n, ok && n >= 0 && n <= 1
}
