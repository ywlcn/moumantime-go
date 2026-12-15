package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SkyBattlePresence struct {
	Account                      string
	Room, Team, Target, LastSeen int64
	Spectating                   bool
}
type SkyBattleRoomPresence struct {
	Period         int64
	Players        map[int64]*SkyBattlePresence
	ControllerSeen map[int64]int64
}

const skyBattlePresenceKey = "sky-battle:presence:v1"

func (e *Engine) skyBattlePresence(shared *storage.Role) (*SkyBattleRoomPresence, error) {
	start, _, _ := e.activityPeriod()
	state, err := readPrivate[*SkyBattleRoomPresence](shared, e.skyBattleStateKey(skyBattlePresenceKey))
	if err != nil {
		return nil, err
	}
	if state == nil || state.Period != start {
		state = &SkyBattleRoomPresence{Period: start, Players: map[int64]*SkyBattlePresence{}, ControllerSeen: map[int64]int64{}}
	}
	return state, nil
}

// Presence is independent of battle resolution. Initial positions are a local
// bounded spawn layout; this group neither awards wins nor settles the room.
func (e *Engine) SkyBattlePresenceCommand(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky battle locked")
	}
	state, err := e.skyBattlePresence(shared)
	if err != nil {
		return nil, err
	}
	if op == "leave" {
		if visit := state.Players[actor.ID]; visit != nil && !visit.Spectating {
			world, er := e.skyBattleTeams(shared)
			if er != nil {
				return nil, er
			}
			if team := world.Teams[visit.Team]; team != nil && team.Controller == actor.ID {
				state.ControllerSeen[team.ID] = e.Sec() * 1000
			}
		}
		delete(state.Players, actor.ID)
		return map[string]any{}, writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), state)
	}
	if op != "enterRoom" && op != "heartBeat" {
		return nil, Deny("unknown sky battle presence operation")
	}
	if !e.skyBattleFightWindow() && e.skyBattleSchedule() != 4 {
		return nil, Deny("sky battle room session unavailable")
	}
	if _, err = e.SkyBattleRoomQuery(shared, actor, "getRoomList", gameconfig.Row{"activityId": SkyBattleActivityID, "zoneId": int64(1), "timeId": e.skyBattleSessionID()}); err != nil {
		return nil, err
	}
	book, err := readPrivate[*SkyBattleRoomBook](shared, e.skyBattleStateKey(skyBattleRoomKey))
	if err != nil {
		return nil, err
	}
	world, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, err
	}
	own := world.Teams[world.Membership[actor.ID]]
	now := e.Sec() * 1000
	visit := state.Players[actor.ID]
	if op == "enterRoom" {
		if zone := args.N("zoneId"); zone != 0 && zone != 1 {
			return nil, Deny("unknown sky battle zone")
		}
		target := args.N("targetTeamId")
		spectating := target > 0
		if target == 0 {
			if own == nil {
				return nil, Deny("sky battle team required")
			}
			target = own.ID
		}
		roomID := int64(0)
		for _, room := range book.Rooms {
			for _, entry := range room.Teams {
				if entry.Team.ID == target {
					roomID = room.ID
				}
			}
		}
		if roomID == 0 || world.Teams[target] == nil {
			return nil, Deny("sky battle team has no assigned room")
		}
		if visit == nil && len(state.Players) >= 10000 {
			return nil, Deny("sky battle room presence full")
		}
		teamID := int64(0)
		if own != nil {
			teamID = own.ID
		}
		visit = &SkyBattlePresence{Account: actor.Account, Room: roomID, Team: teamID, Target: target, Spectating: spectating, LastSeen: now}
		state.Players[actor.ID] = visit
	} else {
		if visit == nil {
			return nil, Deny("sky battle room entry required")
		}
		if !visit.Spectating && (own == nil || own.ID != visit.Team) {
			return nil, Deny("sky battle membership changed")
		}
		visit.LastSeen = now
	}
	var room *SkyBattleRoom
	for i := range book.Rooms {
		if book.Rooms[i].ID == visit.Room {
			room = &book.Rooms[i]
			break
		}
	}
	if room == nil {
		return nil, Deny("sky battle room missing")
	}
	for _, entry := range room.Teams {
		if state.ControllerSeen[entry.Team.ID] == 0 {
			state.ControllerSeen[entry.Team.ID] = now
		}
	}
	if !visit.Spectating && own != nil && own.Controller == actor.ID {
		state.ControllerSeen[own.ID] = now
	}
	if op == "heartBeat" {
		controller, last := int64(0), int64(0)
		if !visit.Spectating && own != nil {
			controller = own.Controller
			last = state.ControllerSeen[own.ID]
		}
		return map[string]any{"controllerId": controller, "lastOperationTime": last}, writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), state)
	}
	focusFloor := int64(1)
	for _, entry := range room.Teams {
		if entry.Team.ID == visit.Target {
			focusFloor = entry.Floor
		}
	}
	var myTeam any
	others := []any{}
	for index, entry := range room.Teams {
		if entry.Floor != focusFloor {
			continue
		}
		team := world.Teams[entry.Team.ID]
		if team == nil {
			return nil, Deny("sky battle room member team missing")
		}
		// Current team authority/orders must not be taken from the frozen room copy.
		position, er := e.skyBattleRoomPosition(shared, team.ID, index)
		if er != nil {
			return nil, er
		}
		row, er := e.skyBattleCombatView(shared, team, entry, skyBattleRoomRanks(room)[team.ID], position)
		if er != nil {
			return nil, er
		}
		if !visit.Spectating && team.ID == visit.Team {
			myTeam = row
		} else {
			others = append(others, row)
		}
	}
	if !visit.Spectating && myTeam == nil {
		return nil, Deny("sky battle team is not in assigned room")
	}
	out := map[string]any{"activityId": SkyBattleActivityID, "zoneId": int64(1), "roomId": room.ID, "timeId": e.skyBattleSessionID(), "floor": skyBattleViewFloor(myTeam, others, visit.Target), "spectating": visit.Spectating, "spectateTeamId": visit.Target, "myTeam": myTeam, "otherTeams": others, "finished": false, "settled": false, "totalRank": int64(0), "highestFloorTeamsNum": int64(0), "topTeamCount": int64(len(room.Teams)), "promoteTopN": int64(0), "fightOpenTime": e.skyBattleFightBegin() * 1000}
	return out, writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), state)
}

func skyBattleViewFloor(own any, others []any, target int64) int64 {
	if m, ok := own.(map[string]any); ok {
		return gameconfig.Number(m["floor"])
	}
	for _, v := range others {
		m := v.(map[string]any)
		if gameconfig.Number(m["teamBaseInfo"].(map[string]any)["teamId"]) == target {
			return gameconfig.Number(m["floor"])
		}
	}
	return 1
}
