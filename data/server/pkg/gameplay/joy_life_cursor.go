package gameplay

import "shiguang/pkg/storage"

// These coordinates select a display location before an event request. Resuming
// an already-entered map is entirely client-side and sends no missionEnterFloor.
func (e *Engine) JoyLifeCursorSetting(actor *storage.Role, id, value int64) error {
	if Get(actor, 16180) == JoyLifeCivilizationActivityID || Get(actor, 16180) == JoyLifeCivilizationAgainActivityID {
		return e.joyCivilCursorSetting(actor, id, value)
	}
	if id != 22180 && id != 23180 {
		return Deny("invalid joy life cursor key")
	}
	limit := int64(9)
	if id == 23180 {
		limit = 5
	}
	if value < 0 || value >= limit {
		return Deny("joy life cursor outside map")
	}
	start, end, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return err
	}
	if value != 0 {
		if p == nil || p.Period != start || e.Sec() >= end || p.PVE == nil {
			return Deny("joy life entered mission required")
		}
		var unique int64
		count := 0
		valid := false
		for mission, m := range p.PVE.Missions {
			if m == nil || m.MissionID != mission {
				continue
			}
			terrain, er := e.joyLifeTerrain(mission)
			if er != nil {
				return er
			}
			count++
			unique = mission
			for _, g := range terrain {
				if (id == 22180 && g.X == value) || (id == 23180 && g.Y == value) {
					valid = true
					break
				}
			}
		}
		if !valid {
			return Deny("joy life cursor outside entered terrain")
		}
		// Only one actual entered map is unambiguous. With several maps the original
		// client can resume any of them without a request; don't invent a selection.
		if p.PVE.CurrentMission == 0 && count == 1 {
			p.PVE.CurrentMission = unique
			if err = writePrivate(actor, joyLifeStateKey, p); err != nil {
				return err
			}
		}
	}
	actor.Set(id, value)
	return nil
}
