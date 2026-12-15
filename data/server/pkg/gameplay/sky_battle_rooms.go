package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local first points session: eight actual teams per room, frozen after team
// formation closes. Battle/settlement remains separate from room assignment.
type SkyBattleRoomTeam struct {
	Team                             SkyBattleTeam
	Floor, Rank, Score, ReachSeconds int64
}
type SkyBattleRoom struct {
	ID    int64
	Teams []SkyBattleRoomTeam
}
type SkyBattleRoomBook struct {
	Period int64
	Rooms  []SkyBattleRoom
}

const skyBattleRoomKey = "sky-battle:rooms:v1"

func (e *Engine) SkyBattleRoomQuery(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("timeId") == 5 {
		return e.SkyBattleQualificationQuery(shared, actor, op, args)
	}
	if args.N("activityId") != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky battle locked")
	}
	if z := args.N("zoneId"); z != 0 && z != 1 {
		return nil, Deny("unknown sky battle zone")
	}
	if op == "getZoneList" {
		return map[string]any{"zoneList": []any{map[string]any{"zoneId": int64(1)}}}, nil
	}
	if op != "getRoomList" && op != "getRoomDetail" {
		return nil, Deny("unknown sky battle room query")
	}
	// Only the first points session is currently backed by real teams. Do not
	// manufacture knockout qualification or results for later sessions.
	if id := args.N("timeId"); id != 0 && id != 3 {
		return nil, Deny("sky battle session unavailable")
	}
	start, _, _ := e.activityPeriod()
	book, err := readPrivate[*SkyBattleRoomBook](shared, skyBattleRoomKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != start {
		book = &SkyBattleRoomBook{Period: start, Rooms: []SkyBattleRoom{}}
		if e.skyBattleSchedule() >= 3 {
			world, er := e.skyBattleTeams(shared)
			if er != nil {
				return nil, er
			}
			ids := []int64{}
			for id := range world.Teams {
				ids = append(ids, id)
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			for i, id := range ids {
				if i%8 == 0 {
					book.Rooms = append(book.Rooms, SkyBattleRoom{ID: start*1000 + int64(len(book.Rooms)) + 1, Teams: []SkyBattleRoomTeam{}})
				}
				team := *world.Teams[id]
				team.Members = append([]SkyBattleMember(nil), team.Members...)
				team.Applicants = nil
				room := &book.Rooms[len(book.Rooms)-1]
				room.Teams = append(room.Teams, SkyBattleRoomTeam{Team: team, Floor: 1})
			}
			if err = writePrivate(shared, skyBattleRoomKey, book); err != nil {
				return nil, err
			}
		}
	}
	settled := false
	frozen, er := readPrivate[*SkyBattleSettlement](shared, skyBattleSettleKey)
	if er != nil {
		return nil, er
	}
	if frozen != nil && frozen.Period == start {
		book = &SkyBattleRoomBook{Period: start, Rooms: frozen.Rooms}
		settled = true
	}
	if op == "getRoomList" {
		rows := []any{}
		for _, room := range book.Rooms {
			rows = append(rows, map[string]any{"roomId": room.ID, "finished": e.skyBattlePointsFinished(), "teamCount": int64(len(room.Teams))})
		}
		return map[string]any{"zoneId": int64(1), "timeId": int64(3), "roomList": rows}, nil
	}
	for _, room := range book.Rooms {
		if room.ID != args.N("roomId") {
			continue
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
			row["roomRank"] = skyBattleRoomRanks(&room)[entry.Team.ID]
			row["settleRank"] = entry.Rank
			row["settleScore"] = entry.Score
			row["reachFloorTime"] = entry.ReachSeconds
			rows = append(rows, row)
		}
		return map[string]any{"roomId": room.ID, "zoneId": int64(1), "timeId": int64(3), "settled": settled, "teamList": rows}, nil
	}
	return nil, Deny("sky battle room missing")
}
