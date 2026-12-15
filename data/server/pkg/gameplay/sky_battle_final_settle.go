package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const skyBattleFinalSettlementKey = "sky-battle:final-settlement:v1"
const skyBattleFinalReceiptKey = "sky-battle:final-receipt:v1"
const skyBattleChampionsKey = "sky-battle:champions:v1"

type SkyBattleChampion struct {
	Period int64
	Team   SkyBattleTeam
}

func (e *Engine) skyBattleFinalFinished() bool {
	p, _, _ := e.activityPeriod()
	return e.Sec() >= p+5*86400
}

// The local final is a single actual eight-team floor contest; stable team ID
// breaks equal floor/reach ties. No fake knock-out duel or phantom champion.
func (e *Engine) skyBattleFinalFreeze(world *storage.Role) (*SkyBattleSettlement, error) {
	if !e.skyBattleFinalFinished() {
		return nil, Deny("sky final unfinished")
	}
	p, _, _ := e.activityPeriod()
	v, err := readPrivate[*SkyBattleSettlement](world, skyBattleFinalSettlementKey)
	if err != nil {
		return nil, err
	}
	if v != nil && v.Period == p {
		return v, nil
	}
	book, err := e.skyBattleFinalRooms(world)
	if err != nil {
		return nil, err
	}
	room := book.Rooms[0]
	room.Teams = append([]SkyBattleRoomTeam(nil), room.Teams...)
	sort.Slice(room.Teams, func(i, j int) bool {
		a, b := room.Teams[i], room.Teams[j]
		if a.Floor != b.Floor {
			return a.Floor > b.Floor
		}
		if a.ReachSeconds != b.ReachSeconds {
			return a.ReachSeconds < b.ReachSeconds
		}
		return a.Team.ID < b.Team.ID
	})
	for i := range room.Teams {
		room.Teams[i].Rank = int64(i + 1)
		room.Teams[i].Score = 8 - int64(i)
		room.Teams[i].Team.Members = append([]SkyBattleMember(nil), room.Teams[i].Team.Members...)
	}
	v = &SkyBattleSettlement{Period: p, Rooms: []SkyBattleRoom{room}}
	if err = writePrivate(world, skyBattleFinalSettlementKey, v); err != nil {
		return nil, err
	}
	if len(room.Teams) > 0 {
		archive, er := readPrivate[[]SkyBattleChampion](world, skyBattleChampionsKey)
		if er != nil {
			return nil, er
		}
		found := false
		for _, row := range archive {
			if row.Period == p {
				found = true
			}
		}
		if !found {
			archive = append(archive, SkyBattleChampion{Period: p, Team: room.Teams[0].Team})
			if len(archive) > 16 {
				archive = archive[len(archive)-16:]
			}
			if er = writePrivate(world, skyBattleChampionsKey, archive); er != nil {
				return nil, er
			}
		}
	}
	return v, nil
}
func (e *Engine) SkyBattleFinalSettle(world, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 805 || Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky final locked")
	}
	if id := args.N("timeId"); id != 0 && id != 5 {
		return nil, Deny("sky final time invalid")
	}
	v, err := e.skyBattleFinalFreeze(world)
	if err != nil {
		return nil, err
	}
	room := v.Rooms[0]
	if id := args.N("roomId"); id != 0 && id != room.ID {
		return nil, Deny("sky final room invalid")
	}
	var own *SkyBattleRoomTeam
	for i := range room.Teams {
		for _, m := range room.Teams[i].Team.Members {
			if m.PlayerID == actor.ID && m.Account == actor.Account {
				own = &room.Teams[i]
			}
		}
	}
	if own == nil {
		return nil, Deny("sky final participant required")
	}
	rec, err := readPrivate[*SkyBattleScoreReceipt](actor, skyBattleFinalReceiptKey)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.Period != v.Period {
		if err = e.skyBattleGrantScore(actor, own.Score); err != nil {
			return nil, err
		}
		rec = &SkyBattleScoreReceipt{Period: v.Period, Room: room.ID, Team: own.Team.ID, Score: own.Score}
		if err = writePrivate(actor, skyBattleFinalReceiptKey, rec); err != nil {
			return nil, err
		}
	} else if rec.Room != room.ID || rec.Team != own.Team.ID || rec.Score != own.Score {
		return nil, Deny("sky final receipt mismatch")
	}
	rows := []any{}
	for _, entry := range room.Teams {
		row := skyBattleTeamView(&entry.Team, false)
		power := int64(0)
		for _, m := range entry.Team.Members {
			power += m.FormationPower
		}
		row["totalPower"] = power
		row["floor"] = entry.Floor
		row["reachFloorTime"] = entry.ReachSeconds
		row["settleRank"] = entry.Rank
		row["settleScore"] = entry.Score
		rows = append(rows, row)
	}
	settle := map[string]any{"zoneId": int64(1), "roomId": room.ID, "timeId": int64(5), "schedule": int64(4), "round": int64(1), "teamList": rows}
	return map[string]any{"zoneId": int64(1), "roomId": room.ID, "timeId": int64(5), "myTeamId": own.Team.ID, "mySettleRank": own.Rank, "mySettleScore": own.Score, "settle": settle, "promoted": false, "settleTopN": int64(0)}, nil
}
