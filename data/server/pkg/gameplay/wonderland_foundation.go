package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

const WonderlandActivityID int64 = 819
const wonderUserKey = "wonderland:user:v1"
const wonderWorldKey = "wonderland:world:v1"

type WonderlandPosition struct {
	X int64 `json:"x" msgpack:"x"`
	Y int64 `json:"y" msgpack:"y"`
}
type WonderlandIsland struct {
	ID       int64               `json:"isLandId" msgpack:"isLandId"`
	Keys     int64               `json:"keyNum" msgpack:"keyNum"`
	Progress int64               `json:"exploreProgress" msgpack:"exploreProgress"`
	Lattice  []WonderlandLattice `json:"lattice" msgpack:"lattice"`
}
type WonderlandFloor struct {
	BoxGroup *WonderlandBoxGroup `json:"localBoxGroup,omitempty" msgpack:"-"`
	ID       int64               `json:"floorId" msgpack:"floorId"`
	Islands  []WonderlandIsland  `json:"islands" msgpack:"islands"`
}
type WonderlandUser struct {
	Explored int64
	// No trigger-mall producer is enabled yet. Persist the actual empty state.
	TriggerMalls          []any
	LastFloorEnter        int64
	Floor                 int64
	Period, Union, Island int64
	Group                 string
	Entered               bool
	Position              WonderlandPosition
}
type WonderlandGroup struct {
	BossDays          map[int64]*WonderlandBoss
	Presence          map[int64]*WonderlandPresence
	PvpPowers         map[int64]int64
	Server            int64 // Captured only on real new group creation; legacy zero is not guessed.
	FloorBoxes        map[int64]*WonderlandFloorBox
	MemberFloors      map[int64]int64
	MaxFloor          int64
	Floors            map[int64]*WonderlandFloor
	GuardianFloors    map[int64]map[int64]*WonderlandGuardian
	Guardians         map[int64]*WonderlandGuardian
	Union, Level, Exp int64
	Floor             WonderlandFloor
	Members           map[int64]string
}
type WonderlandWorld struct {
	Period int64
	Groups map[string]*WonderlandGroup
}

func (e *Engine) wonderFirstFloor() (WonderlandFloor, WonderlandPosition, error) {
	return e.wonderFloor(1)
}
func (e *Engine) wonderFloor(floorID int64) (WonderlandFloor, WonderlandPosition, error) {
	floor := WonderlandFloor{ID: floorID, Islands: []WonderlandIsland{}}
	mapID := int64(0)
	for _, r := range e.Config.Tables["WonderlandMap"] {
		if r.N("activity_type") == 251 && r.N("id") == floorID {
			mapID = r.N("map")
		}
	}
	if mapID <= 0 {
		return floor, WonderlandPosition{}, Deny("wonderland map unavailable")
	}
	entries := map[int64]WonderlandPosition{}
	for _, r := range e.Config.Tables["WonderlandIsland"] {
		if r.N("activity_type") != 251 || r.N("mapId") != mapID {
			continue
		}
		id := r.N("id")
		raw, ok := r["mapParam"].(string)
		if !ok || id <= 0 {
			return floor, WonderlandPosition{}, Deny("invalid wonderland island")
		}
		found := false
		for _, cell := range strings.Split(raw, "|") {
			bits := strings.Split(cell, "=")
			if len(bits) != 2 {
				return floor, WonderlandPosition{}, Deny("invalid wonderland grid")
			}
			xy := strings.Split(bits[0], ",")
			if len(xy) != 2 {
				return floor, WonderlandPosition{}, Deny("invalid wonderland position")
			}
			x, a := strconv.ParseInt(xy[0], 10, 64)
			y, b := strconv.ParseInt(xy[1], 10, 64)
			kind, c := strconv.ParseInt(bits[1], 10, 64)
			if a != nil || b != nil || c != nil || x < 0 || y < 0 || kind < 0 || kind > 4 {
				return floor, WonderlandPosition{}, Deny("invalid wonderland terrain")
			}
			if kind == 4 {
				entries[id] = WonderlandPosition{x, y}
				found = true
			}
		}
		if !found {
			return floor, WonderlandPosition{}, Deny("wonderland entry unavailable")
		}
		floor.Islands = append(floor.Islands, WonderlandIsland{ID: id, Lattice: []WonderlandLattice{}})
	}
	sort.Slice(floor.Islands, func(i, j int) bool { return floor.Islands[i].ID < floor.Islands[j].ID })
	if len(floor.Islands) == 0 {
		return floor, WonderlandPosition{}, Deny("wonderland islands unavailable")
	}
	return floor, entries[floor.Islands[0].ID], nil
}

// Foundation-only enrollment. Public Main/Detail remain unpublished until the
// actual exploration and event configuration are implemented.
func (e *Engine) WonderlandFoundation(world, actor *storage.Role, op string, activity int64) (any, error) {
	if actor.ID <= 0 || actor.Account == "" || actor.Account == world.Account {
		return nil, Deny("invalid wonderland actor")
	}
	if op != "enterActivity" && op != "getUserData" && op != "leaveActivity" {
		return nil, Deny("unknown wonderland operation")
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	if op == "leaveActivity" {
		if activity != 0 || u == nil || !u.Entered {
			return nil, Deny("wonderland not entered")
		}
		u.Entered = false
		return map[string]any{}, writePrivate(actor, wonderUserKey, u)
	}
	if activity != WonderlandActivityID || Get(actor, Key(2004, 6160)) == 0 {
		return nil, Deny("wonderland locked")
	}
	period, end, show := e.activityPeriod()
	displayRead := op == "getUserData" && e.Sec() >= end && e.Sec() < show
	if e.Sec() < period+86400 || e.Sec() >= end && !displayRead {
		return nil, Deny("wonderland activity unavailable")
	}
	if displayRead {
		if _, er := e.WonderlandActivityGroup(world, actor, activity); er != nil {
			return nil, er
		}
	}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	union := int64(0)
	for _, g := range unions.Guilds {
		if g == nil {
			continue
		}
		if m, ok := g.Members[actor.ID]; ok {
			if union != 0 || g.ID <= 0 || m.Account != actor.Account {
				return nil, Deny("wonderland membership mismatch")
			}
			union = g.ID
		}
	}
	group := fmt.Sprintf("p:%d", actor.ID)
	if union > 0 {
		group = fmt.Sprintf("u:%d", union)
	}
	if u != nil && u.Period == period && (u.Union != union || u.Group != group) {
		return nil, Deny("wonderland membership changed this period")
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != period {
		book = &WonderlandWorld{Period: period, Groups: map[string]*WonderlandGroup{}}
	}
	if book.Groups == nil {
		book.Groups = map[string]*WonderlandGroup{}
	}
	total := 0
	known := false
	for name, old := range book.Groups {
		if old == nil {
			return nil, Deny("invalid wonderland group")
		}
		total += len(old.Members)
		if _, exists := old.Members[actor.ID]; exists {
			if name != group {
				return nil, Deny("wonderland participant group mismatch")
			}
			known = true
		}
	}
	if total > 4096 || !known && total >= 4096 {
		return nil, Deny("wonderland participant limit")
	}
	g := book.Groups[group]
	if g == nil {
		if len(book.Groups) >= 4096 {
			return nil, Deny("wonderland group limit")
		}
		floor, pos, er := e.wonderFirstFloor()
		if er != nil {
			return nil, er
		}
		g = &WonderlandGroup{Server: Get(actor, 1061), Union: union, Level: 1, Floor: floor, Members: map[int64]string{}}
		book.Groups[group] = g
		u = &WonderlandUser{Period: period, Union: union, Group: group, Island: floor.Islands[0].ID, Position: pos}
	}
	boatLevel, _, boatErr := e.wonderBoatLevel(g.Exp)
	if boatErr != nil {
		return nil, boatErr
	}
	if g.Union != union || g.Level != boatLevel || g.Floor.ID != 1 || len(g.Floor.Islands) == 0 {
		return nil, Deny("invalid wonderland foundation state")
	}
	if g.Members == nil {
		g.Members = map[int64]string{}
	}
	if old, ok := g.Members[actor.ID]; ok && old != actor.Account {
		return nil, Deny("wonderland player mismatch")
	}
	if _, ok := g.Members[actor.ID]; !ok && len(g.Members) >= 4096 {
		return nil, Deny("wonderland member limit")
	}
	if u == nil || u.Period != period {
		floor, pos, er := e.wonderFirstFloor()
		if er != nil {
			return nil, er
		}
		u = &WonderlandUser{Period: period, Union: union, Group: group, Island: floor.Islands[0].ID, Position: pos}
	}
	floor := wonderFloorState(g, wonderFloorID(u))
	if floor == nil || wonderFloorID(u) > wonderMaxFloor(g) {
		return nil, Deny("wonderland player floor unavailable")
	}
	team, err := e.FormationBattleTeam(actor, 1)
	if err != nil {
		return nil, err
	}
	power := int64(0)
	for _, giant := range team.Giants {
		if giant.Power < 0 || power > 9007199254740991-giant.Power {
			return nil, Deny("wonderland power overflow")
		}
		power += giant.Power
	}
	power, err = e.wonderBoatScale(power, g.Level)
	if err != nil {
		return nil, err
	}
	if len(u.TriggerMalls) != 0 {
		return nil, Deny("wonderland trigger mall configuration unavailable")
	}
	if u.TriggerMalls == nil {
		u.TriggerMalls = []any{}
	}
	u.Explored = wonderExplorationScores(g)[actor.ID]
	if !displayRead {
		g.Members[actor.ID] = actor.Account
		if g.PvpPowers == nil {
			g.PvpPowers = map[int64]int64{}
		}
		g.PvpPowers[actor.ID] = power
		if g.MemberFloors == nil {
			g.MemberFloors = map[int64]int64{}
		}
		g.MemberFloors[actor.ID] = wonderFloorID(u)
		u.Entered = true
		if err = writePrivate(world, wonderWorldKey, book); err != nil {
			return nil, err
		}
		if err = writePrivate(actor, wonderUserKey, u); err != nil {
			return nil, err
		}
	}
	quota, err := e.WonderlandAssistCounts(actor)
	if err != nil {
		return nil, err
	}
	maxProgress, err := e.wonderMaxFloorProgress(g)
	if err != nil {
		return nil, err
	}
	donation, err := e.wonderDonationState(actor)
	if err != nil {
		return nil, err
	}
	data := map[string]any{"dusableDonateNum": int64(3) - donation.Used, "mallInfo": u.TriggerMalls, "helpNum": 1 - quota.Helped, "unionId": union, "unionData": map[string]any{"boatLevel": g.Level, "boatExp": g.Exp, "maxFloorId": wonderMaxFloor(g), "maxFloorExploreProgress": maxProgress}, "floorId": floor.ID, "isLand": u.Island, "position": u.Position, "rank": int64(0), "score": wonderExplorationScores(g)[actor.ID], "buffs": []any{}, "power": power, "patrons": []any{map[string]any{"propId": int64(2110), "basePower": power}}, "bossNum": int64(0), "lastBossDeadTime": int64(0)}
	result := map[string]any{"userData": data, "floor": *floor, "bossData": nil}
	if err = e.wonderBossFoundation(world, actor, result); err != nil {
		return nil, err
	}
	return result, nil
}
