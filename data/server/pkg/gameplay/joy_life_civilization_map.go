package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// Mission records live only in JoyLifeCivilization.Missions. This record owns
// menu timestamps and the selected map, never another copy of completion.
type joyCivilMapState struct {
	Period, CurrentMission, EnteredMS, LeftMS int64
	InMenu                                    bool
}

func joyCivilMapKey(id int64) string { return fmt.Sprintf("joy-life:civilization:%d:map:v1", id) }

func (e *Engine) joyCivilCursorSetting(r *storage.Role, key, value int64) error {
	if (key != 22180 && key != 23180) || value < 0 {
		return Deny("invalid civilization cursor")
	}
	selected, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return err
	}
	if selected != JoyLifeCivilizationActivityID && selected != JoyLifeCivilizationAgainActivityID {
		return Deny("civilization cursor context mismatch")
	}
	p, err := e.joyCivilState(r, selected, false)
	if err != nil {
		return err
	}
	valid := value == 0
	if !valid {
		for mission, m := range p.Missions {
			if m == nil || m.MissionID != mission {
				continue
			}
			terrain, er := e.joyCivilTerrain(p, mission)
			if er != nil {
				return er
			}
			for _, g := range terrain {
				if (key == 22180 && g.X == value) || (key == 23180 && g.Y == value) {
					valid = true
					break
				}
			}
		}
	}
	if !valid {
		return Deny("civilization cursor outside entered terrain")
	}
	r.Set(key, value)
	return nil
}

func (e *Engine) joyCivilTerrain(p *JoyLifeCivilization, id int64) ([]*JoyLifeGrid, error) {
	row := e.joyCivilRow("JoylifeMission", p.Kind, id)
	if row == nil {
		return nil, Deny("unknown civilization mission")
	}
	out := []*JoyLifeGrid{}
	for i, entry := range strings.Split(fmt.Sprint(row["terrain"]), "|") {
		parts := strings.Split(entry, "=")
		if len(parts) != 2 {
			return nil, Deny("invalid civilization terrain")
		}
		pos := strings.Split(parts[0], ",")
		if len(pos) != 3 {
			return nil, Deny("invalid civilization coordinates")
		}
		x, a := strconv.ParseInt(pos[0], 10, 64)
		y, b := strconv.ParseInt(pos[1], 10, 64)
		event, c := strconv.ParseInt(parts[1], 10, 64)
		if a != nil || b != nil || c != nil || x != int64(i+1) || y != 0 || event <= 0 {
			return nil, Deny("invalid civilization linear map")
		}
		out = append(out, &JoyLifeGrid{X: x, Y: y, EventID: event})
	}
	if len(out) < 2 || out[0].EventID != 1000 || out[len(out)-1].EventID != 2000 {
		return nil, Deny("invalid civilization endpoints")
	}
	return out, nil
}

func (e *Engine) JoyLifeCivilizationMapCommand(r *storage.Role, op string, id, mission int64) (any, error) {
	selected, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if (id != JoyLifeCivilizationActivityID && id != JoyLifeCivilizationAgainActivityID) || selected != id || Get(r, 16180) != id {
		return nil, Deny("civilization is not current activity")
	}
	p, err := e.joyCivilState(r, id, false)
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilSettle(p); err != nil {
		return nil, err
	}
	v, err := readPrivate[*joyCivilMapState](r, joyCivilMapKey(id))
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != p.Period {
		v = &joyCivilMapState{Period: p.Period}
	}
	var out any
	switch op {
	case "enterPracticeMenu":
		if !v.InMenu {
			v.InMenu = true
			v.EnteredMS = e.joyLifeNowMS()
		}
		out = map[string]any{"enteredTime": v.EnteredMS, "missionInfoList": joyLifeMissionList(&JoyLifePractice{PVE: &JoyLifePVE{Missions: p.Missions}})}
	case "leavePracticeMenu":
		if !v.InMenu {
			return nil, Deny("civilization practice menu is not open")
		}
		v.InMenu = false
		v.LeftMS = e.joyLifeNowMS()
		out = map[string]any{"leftTime": v.LeftMS}
	case "missionEnterFloor":
		row := e.joyCivilRow("JoylifeMission", p.Kind, mission)
		if row == nil || p.StateID < row.N("stateLimit") {
			return nil, Deny("civilization mission locked")
		}
		if _, err = e.joyCivilTerrain(p, mission); err != nil {
			return nil, err
		}
		// Original getMaxMissionConfig advances global ID, including across types.
		for _, prev := range e.Config.Tables["JoylifeMission"] {
			if prev.N("activity_type") == p.Kind && prev.N("id") < mission {
				m := p.Missions[prev.N("id")]
				if m == nil || !m.Finish {
					return nil, Deny("previous civilization mission incomplete")
				}
			}
		}
		if p.Missions[mission] != nil {
			return nil, Deny("civilization mission already entered")
		}
		if p.Missions == nil {
			p.Missions = map[int64]*JoyLifeMission{}
		}
		p.Missions[mission] = &JoyLifeMission{MissionID: mission, Grids: []*JoyLifeGrid{}, Subsections: []int64{}}
		v.CurrentMission = mission
		r.Set(22180, int64(0))
		r.Set(23180, int64(0))
		out = map[string]any{"missionInfo": p.Missions[mission]}
	default:
		return nil, Deny("unsupported civilization map operation")
	}
	if err = writePrivate(r, joyCivilKey(id), p); err != nil {
		return nil, err
	}
	if err = writePrivate(r, joyCivilMapKey(id), v); err != nil {
		return nil, err
	}
	return out, nil
}
