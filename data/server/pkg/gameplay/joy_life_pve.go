package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type JoyLifeGrid struct {
	X            int64 `json:"x" msgpack:"x"`
	Y            int64 `json:"y" msgpack:"y"`
	EventID      int64 `json:"eventId" msgpack:"eventId"`
	FinishStatus int64 `json:"finishStatus" msgpack:"finishStatus"`
}
type JoyLifeMission struct {
	MissionID   int64          `json:"missionId" msgpack:"missionId"`
	Grids       []*JoyLifeGrid `json:"hasExploreGridList" msgpack:"hasExploreGridList"`
	Subsections []int64        `json:"subsectionGetList" msgpack:"subsectionGetList"`
	Finish      bool           `json:"finish" msgpack:"finish"`
}
type JoyLifePVE struct {
	CurrentMission int64
	Battle         *JoyLifeFight
	Items          map[int64]int64
	Behaviors      map[string]*JoyLifeBehavior
	Entered, Left  int64
	InMenu         bool
	Missions       map[int64]*JoyLifeMission
}

func joyLifePVE(p *JoyLifePractice) *JoyLifePVE {
	if p.PVE == nil {
		p.PVE = &JoyLifePVE{Missions: map[int64]*JoyLifeMission{}}
	}
	if p.PVE.Missions == nil {
		p.PVE.Missions = map[int64]*JoyLifeMission{}
	}
	return p.PVE
}
func joyLifeMissionList(p *JoyLifePractice) []any {
	v := joyLifePVE(p)
	keys := []int64{}
	for id := range v.Missions {
		keys = append(keys, id)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := []any{}
	for _, id := range keys {
		out = append(out, v.Missions[id])
	}
	return out
}
func (e *Engine) joyLifeTerrain(id int64) ([]*JoyLifeGrid, error) {
	row := e.joyLifeConfig("JoylifeMission", "id", id)
	if row == nil {
		return nil, Deny("unknown joy life mission")
	}
	out := []*JoyLifeGrid{}
	for _, v := range strings.Split(fmt.Sprint(row["terrain"]), "|") {
		parts := strings.Split(v, "=")
		if len(parts) != 2 {
			return nil, Deny("invalid mission terrain")
		}
		pos := strings.Split(parts[0], ",")
		if len(pos) != 3 {
			return nil, Deny("invalid terrain position")
		}
		x, er := strconv.ParseInt(pos[0], 10, 64)
		y, er2 := strconv.ParseInt(pos[1], 10, 64)
		event, er3 := strconv.ParseInt(parts[1], 10, 64)
		if er != nil || er2 != nil || er3 != nil || x < 0 || x >= 9 || y < 0 || y >= 5 {
			return nil, Deny("invalid terrain coordinates")
		}
		out = append(out, &JoyLifeGrid{X: x, Y: y, EventID: event})
	}
	return out, nil
}
func (e *Engine) JoyLifePVECommand(actor *storage.Role, op string, activityID, missionID, x, y int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life PVE outside active period")
	}
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, err
	}
	if err = e.joyLifeSettle(p); err != nil {
		return nil, err
	}
	v := joyLifePVE(p)
	var out any
	switch op {
	case "enterPracticeMenu":
		v.InMenu = true
		v.Entered = e.joyLifeNowMS()
		out = map[string]any{"enteredTime": v.Entered, "missionInfoList": joyLifeMissionList(p)}
	case "leavePracticeMenu":
		if !v.InMenu {
			return nil, Deny("practice menu is not open")
		}
		v.InMenu = false
		v.Left = e.joyLifeNowMS()
		out = map[string]any{"leftTime": v.Left}
	case "missionEnterFloor":
		row := e.joyLifeConfig("JoylifeMission", "id", missionID)
		if row == nil || p.StateID < row.N("stateLimit") {
			return nil, Deny("mission locked")
		}
		var previous int64
		for _, r := range e.Config.Tables["JoylifeMission"] {
			if r.N("activity_type") == 220 && r.N("type") == row.N("type") && r.N("floor") < row.N("floor") && r.N("id") > previous {
				previous = r.N("id")
			}
		}
		if previous > 0 && (v.Missions[previous] == nil || !v.Missions[previous].Finish) {
			return nil, Deny("previous mission incomplete")
		}
		if v.Missions[missionID] == nil {
			v.Missions[missionID] = &JoyLifeMission{MissionID: missionID, Grids: []*JoyLifeGrid{}, Subsections: []int64{}}
		}
		v.CurrentMission = missionID
		actor.Set(22180, int64(0))
		actor.Set(23180, int64(0))
		out = map[string]any{"missionInfo": v.Missions[missionID]}
	case "exploreGrid":
		m := v.Missions[missionID]
		if m == nil || m.Finish {
			return nil, Deny("mission not active")
		}
		terrain, er := e.joyLifeTerrain(missionID)
		if er != nil {
			return nil, er
		}
		var target *JoyLifeGrid
		for _, g := range terrain {
			if g.X == x && g.Y == y {
				target = g
				break
			}
		}
		if target == nil || target.EventID == 1000 {
			return nil, Deny("invalid exploration target")
		}
		for _, g := range m.Grids {
			if g.X == x && g.Y == y {
				return nil, Deny("grid already explored")
			}
		}
		if target.EventID == 2000 {
			for _, g := range terrain {
				if g.EventID == 1000 || g.EventID == 2000 {
					continue
				}
				done := false
				for _, seen := range m.Grids {
					if seen.X == g.X && seen.Y == g.Y && seen.FinishStatus == 2 {
						done = true
						break
					}
				}
				if !done {
					return nil, Deny("mission has unfinished events")
				}
			}
			m.Finish = true
			target.FinishStatus = 2
		} else {
			event := e.joyLifeConfig("JoylifeMissionEvent", "id", target.EventID)
			if event != nil && (event.N("type") == 101 || event.N("type") == 102) {
				out, er := e.joyLifeStartFight(actor, p, m, target)
				if er != nil {
					return nil, er
				}
				return out, writePrivate(actor, joyLifeStateKey, p)
			}
			if event == nil || (event.N("type") != 401 && event.N("type") != 402) {
				return nil, Deny("event requires its resolution command")
			}
			target.FinishStatus = 1
		}
		if target.EventID != 2000 {
			m.Grids = append(m.Grids, target)
		}
		out = map[string]any{"missionInfo": m}
	default:
		return nil, Deny("unsupported joy life PVE operation")
	}
	return out, writePrivate(actor, joyLifeStateKey, p)
}
