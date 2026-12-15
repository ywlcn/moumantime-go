package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func skyBattleRoomRanks(room *SkyBattleRoom) map[int64]int64 {
	rows := append([]SkyBattleRoomTeam(nil), room.Teams...)
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Floor != b.Floor {
			return a.Floor > b.Floor
		}
		if a.ReachSeconds != b.ReachSeconds {
			return a.ReachSeconds < b.ReachSeconds
		}
		return a.Team.ID < b.Team.ID
	})
	ranks := map[int64]int64{}
	rank := int64(0)
	for i, row := range rows {
		if i == 0 || rows[i-1].Floor != row.Floor || rows[i-1].ReachSeconds != row.ReachSeconds {
			rank = int64(i + 1)
		}
		ranks[row.Team.ID] = rank
	}
	return ranks
}
func (e *Engine) SkyBattleAssignedRoomID(shared, actor *storage.Role) (int64, error) {
	if e.skyBattleFinalActive() {
		p, _, _ := e.activityPeriod()
		book, err := readPrivate[*SkyBattleRoomBook](shared, skyBattleRoomKey)
		if err != nil {
			return 0, err
		}
		if book == nil || book.Period != p || len(book.Rooms) == 0 {
			return 0, nil
		}
	}
	if e.skyBattleSchedule() < 3 {
		return 0, nil
	}
	if _, err := e.SkyBattleRoomQuery(shared, actor, "getRoomList", gameconfig.Row{"activityId": SkyBattleActivityID, "zoneId": 1, "timeId": e.skyBattleSessionID()}); err != nil {
		return 0, err
	}
	book, err := readPrivate[*SkyBattleRoomBook](shared, e.skyBattleStateKey(skyBattleRoomKey))
	if err != nil {
		return 0, err
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return 0, err
	}
	team := w.Membership[actor.ID]
	if book != nil && team != 0 {
		for _, room := range book.Rooms {
			for _, row := range room.Teams {
				if row.Team.ID == team {
					return room.ID, nil
				}
			}
		}
	}
	return 0, nil
}
func (e *Engine) SkyBattleFloorQuery(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 || e.skyBattleSchedule() < 3 {
		return nil, Deny("sky battle room unavailable")
	}
	if op != "getFloorDetail" && op != "getRoomRank" {
		return nil, Deny("unknown sky battle floor operation")
	}
	if z := args.N("zoneId"); z != 0 && z != 1 {
		return nil, Deny("unknown sky battle zone")
	}
	own, err := e.SkyBattleAssignedRoomID(shared, actor)
	if err != nil {
		return nil, err
	}
	id := args.N("roomId")
	if id == 0 {
		presence, er := e.skyBattlePresence(shared)
		if er != nil {
			return nil, er
		}
		if p := presence.Players[actor.ID]; p != nil {
			id = p.Room
		} else {
			id = own
		}
	}
	book, err := readPrivate[*SkyBattleRoomBook](shared, e.skyBattleStateKey(skyBattleRoomKey))
	if err != nil {
		return nil, err
	}
	var room *SkyBattleRoom
	if book != nil {
		for i := range book.Rooms {
			if book.Rooms[i].ID == id {
				room = &book.Rooms[i]
				break
			}
		}
	}
	if room == nil {
		return nil, Deny("sky battle room missing")
	}
	if op == "getFloorDetail" {
		counts := map[int64]int64{}
		for _, row := range room.Teams {
			counts[row.Floor]++
		}
		floors := []int64{}
		for f := range counts {
			floors = append(floors, f)
		}
		sort.Slice(floors, func(i, j int) bool { return floors[i] < floors[j] })
		list := []any{}
		for _, f := range floors {
			list = append(list, map[string]any{"floor": f, "teamCount": counts[f]})
		}
		return map[string]any{"zoneId": int64(1), "roomId": id, "floorList": list}, nil
	}
	ranks := skyBattleRoomRanks(room)
	rows := append([]SkyBattleRoomTeam(nil), room.Teams...)
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].Team.ID, rows[j].Team.ID
		if ranks[a] != ranks[b] {
			return ranks[a] < ranks[b]
		}
		return a < b
	})
	list := []any{}
	for _, row := range rows {
		if f := args.N("floor"); f != 0 && f != row.Floor {
			continue
		}
		list = append(list, map[string]any{"teamId": row.Team.ID, "teamName": row.Team.Name, "rank": ranks[row.Team.ID], "floor": row.Floor, "reachFloorTime": row.ReachSeconds})
	}
	return map[string]any{"roomId": id, "floor": args.N("floor"), "rankList": list}, nil
}
