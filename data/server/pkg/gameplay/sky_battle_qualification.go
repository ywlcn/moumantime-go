package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const skyBattleQualificationKey = "sky-battle:qualification:v1"

type SkyBattleQualification struct {
	Period    int64
	FinalRoom SkyBattleRoom
	FromRoom  map[int64]int64
}

// Local final: first two actual teams per points room, at most eight globally.
// Equal floor/time is resolved by stable team ID, not fake battles or players.
func (e *Engine) skyBattleQualification(world *storage.Role) (*SkyBattleQualification, error) {
	start, _, _ := e.activityPeriod()
	if e.Sec() < start+4*86400 {
		return nil, Deny("sky qualification pending")
	}
	old, err := readPrivate[*SkyBattleQualification](world, skyBattleQualificationKey)
	if err != nil {
		return nil, err
	}
	if old != nil && old.Period == start {
		return old, nil
	}
	book, err := readPrivate[*SkyBattleRoomBook](world, skyBattleRoomKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != start || len(book.Rooms) == 0 {
		return nil, Deny("sky qualification has no points rooms")
	}
	type pick struct {
		Row  SkyBattleRoomTeam
		Room int64
	}
	rows := []pick{}
	less := func(a, b SkyBattleRoomTeam) bool {
		if a.Floor != b.Floor {
			return a.Floor > b.Floor
		}
		if a.ReachSeconds != b.ReachSeconds {
			return a.ReachSeconds < b.ReachSeconds
		}
		return a.Team.ID < b.Team.ID
	}
	for _, room := range book.Rooms {
		teams := append([]SkyBattleRoomTeam(nil), room.Teams...)
		sort.Slice(teams, func(i, j int) bool { return less(teams[i], teams[j]) })
		for i := 0; i < len(teams) && i < 2; i++ {
			rows = append(rows, pick{teams[i], room.ID})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return less(rows[i].Row, rows[j].Row) })
	if len(rows) > 8 {
		rows = rows[:8]
	}
	v := &SkyBattleQualification{Period: start, FinalRoom: SkyBattleRoom{ID: start*1000 + 501, Teams: []SkyBattleRoomTeam{}}, FromRoom: map[int64]int64{}}
	for _, p := range rows {
		team := p.Row.Team
		team.Members = append([]SkyBattleMember(nil), team.Members...)
		team.Applicants = nil
		team.AttackOrder = append([]int64(nil), team.AttackOrder...)
		team.DefendOrder = append([]int64(nil), team.DefendOrder...)
		v.FinalRoom.Teams = append(v.FinalRoom.Teams, SkyBattleRoomTeam{Team: team, Floor: 1})
		v.FromRoom[team.ID] = p.Room
	}
	if err = writePrivate(world, skyBattleQualificationKey, v); err != nil {
		return nil, err
	}
	return v, nil
}
func (e *Engine) SkyBattleQualificationQuery(world, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 805 || Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky battle locked")
	}
	if args.N("timeId") != 5 || args.N("zoneId") != 0 && args.N("zoneId") != 1 {
		return nil, Deny("sky final session invalid")
	}
	_, err := e.skyBattleQualification(world)
	if err != nil {
		return nil, err
	}
	book, err := e.skyBattleFinalRooms(world)
	if err != nil {
		return nil, err
	}
	room := &book.Rooms[0]
	settled := false
	if e.skyBattleFinalFinished() {
		v, er := e.skyBattleFinalFreeze(world)
		if er != nil {
			return nil, er
		}
		room = &v.Rooms[0]
		settled = true
	}
	if op == "getRoomList" {
		return map[string]any{"zoneId": int64(1), "timeId": int64(5), "roomList": []any{map[string]any{"roomId": room.ID, "teamCount": int64(len(room.Teams)), "finished": e.skyBattleFinalFinished()}}}, nil
	}
	if op != "getRoomDetail" || args.N("roomId") != room.ID {
		return nil, Deny("sky final room missing")
	}
	rows := []any{}
	for _, entry := range room.Teams {
		r := skyBattleTeamView(&entry.Team, false)
		power := int64(0)
		for _, m := range entry.Team.Members {
			power += m.FormationPower
		}
		r["totalPower"] = power
		r["floor"] = entry.Floor
		r["roomRank"] = skyBattleRoomRanks(room)[entry.Team.ID]
		r["settleRank"] = entry.Rank
		r["settleScore"] = entry.Score
		r["reachFloorTime"] = entry.ReachSeconds
		rows = append(rows, r)
	}
	return map[string]any{"zoneId": int64(1), "timeId": int64(5), "roomId": room.ID, "settled": settled, "teamList": rows}, nil
}
