package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const JoyLifeActivityID int64 = 814
const joyLifeStateKey = "joy-life:practice:v1"

// Local timing: one training cycle per 60 seconds, with fractional time kept.
// State rates and base attack come from the original activity_type=220 table.
type JoyLifePractice struct {
	SectID                                                int64
	MountID, RoomID                                       int64
	PVE                                                   *JoyLifePVE
	Forge                                                 *JoyLifeForge
	Period, StateID, Practice, LastTickMS, LastMeditateMS int64
	MenuEnteredMS, MenuLeftMS, LastBreakFailMS            int64
	Meditating, InMenu                                    bool
}

func (e *Engine) joyLifeNowMS() int64 { return e.Sec() * 1000 }

func (e *Engine) joyLifeStateRow(id int64) gameconfig.Row {
	for _, row := range e.Config.Tables["JoylifeState"] {
		if row.N("activity_type") == 220 && row.N("id") == id {
			return row
		}
	}
	return nil
}

func (e *Engine) joyLifePractice(actor *storage.Role) (*JoyLifePractice, error) {
	start, _, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != start {
		var initial gameconfig.Row
		for _, row := range e.Config.Tables["JoylifeState"] {
			if row.N("activity_type") == 220 && (initial == nil || row.N("lv") < initial.N("lv")) {
				initial = row
			}
		}
		if initial == nil {
			return nil, Deny("joy life state configuration missing")
		}
		p = &JoyLifePractice{Period: start, StateID: initial.N("id")}
	}
	if e.joyLifeStateRow(p.StateID) == nil {
		return nil, Deny("unknown saved joy life state")
	}
	if p.SectID == 0 {
		// Local stable four-faction allocation; persisted with the next real command.
		p.SectID = actor.ID%4 + 1
	}
	return p, nil
}

func (e *Engine) joyLifeSettle(p *JoyLifePractice) error {
	if !p.Meditating {
		return nil
	}
	through := min(e.joyLifeNowMS(), (p.Period+6*86400)*1000)
	if through <= p.LastTickMS {
		return nil
	}
	cycles := (through - p.LastTickMS) / 60000
	speed := e.joyLifePracticeSpeed(p)
	if speed <= 0 || p.Practice < 0 || cycles > (9007199254740991-p.Practice)/speed {
		return Deny("joy life practice overflow")
	}
	p.Practice += cycles * speed
	p.LastTickMS += cycles * 60000
	return nil
}

func (e *Engine) joyLifeChange(p *JoyLifePractice) map[string]any {
	_, power := e.joyLifeProperty(p)
	f := joyLifeForge(p)
	f.MaxPower = max(f.MaxPower, power)
	return map[string]any{"lastMeditateTime": p.LastMeditateMS, "practiceSpeed": e.joyLifePracticeSpeed(p), "practiceVal": p.Practice, "powerVal": power, "maxPowerVal": f.MaxPower}
}

func (e *Engine) joyLifeUserData(p *JoyLifePractice) map[string]any {
	r := e.joyLifeStateRow(p.StateID)
	u := e.joyLifeChange(p)
	u["stateId"], u["lastBreakFailTime"] = p.StateID, p.LastBreakFailMS
	u["property"] = map[string]any{"attack": r.N("attributeAdd"), "hp": r.N("attributeAdd") * 10, "attrList": []any{map[string]any{"attrId": int64(1), "attrValue": r.N("attributeAdd") * 10}, map[string]any{"attrId": int64(2), "attrValue": r.N("attributeAdd")}}}
	for _, key := range []string{"sectId", "lastEnergyRecTime", "luckPoint", "score", "drawTimes", "tripodExp", "mountId", "roomId", "activityScore"} {
		u[key] = int64(0)
	}
	u["sectId"] = p.SectID
	u["mountId"], u["roomId"] = p.MountID, p.RoomID
	u["tripodLv"] = int64(1)
	u["tripodEquipment"] = map[string]any{"equipmentId": int64(0)}
	for _, key := range []string{"missionInfoList", "equipmentList", "item", "behaviorDataList"} {
		u[key] = []any{}
	}
	f := joyLifeForge(p)
	prop, _ := e.joyLifeProperty(p)
	u["property"] = prop
	u["tripodLv"] = f.Level
	u["tripodExp"] = f.Exp
	u["drawTimes"] = f.Draws
	u["score"] = f.Score
	u["equipmentList"] = e.joyLifeEquipmentList(p)
	u["missionInfoList"] = joyLifeMissionList(p)
	u["item"] = joyLifeItems(joyLifePVE(p))
	u["behaviorDataList"] = joyLifeBehaviors(joyLifePVE(p))
	if f.Pending != nil {
		u["tripodEquipment"] = f.Pending
	}
	return u
}

func (e *Engine) JoyLifePracticeCommand(actor *storage.Role, op string, activityID int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	switch op {
	case "getUserDataForEnterActivity", "enterSecondMenu", "leaveSecondMenu", "getChangeData", "startMeditate":
	default:
		return nil, Deny("unsupported joy life practice operation")
	}
	start, end, show := e.activityPeriod()
	if op == "getUserDataForEnterActivity" && e.Sec() >= end && e.Sec() < show {
		return e.joyLifeDisplayUserData(actor, start)
	}
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life practice outside active period")
	}
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, err
	}
	if err = e.joyLifeSettle(p); err != nil {
		return nil, err
	}
	energy, err := e.joyLifeEnergy(actor, p)
	if err != nil {
		return nil, err
	}
	var out any
	switch op {
	case "getUserDataForEnterActivity":
		if er := e.JoyLifeActivityUIProject(actor); er != nil {
			return nil, er
		}
		actor.Set(19180, energy.Used)
		actor.Set(7180, joyLifeForge(p).Draws)
		worn, er := e.JoyLifeHasEquipment(actor)
		if er != nil {
			return nil, er
		}
		actor.Set(20180, worn == 1)
		data := e.joyLifeUserData(p)
		data["lockUnionId"] = Get(actor, 1052)
		data["luckPoint"], data["lastEnergyRecTime"] = energy.Luck, energy.Anchor*1000
		out = map[string]any{"userData": data}
	case "enterSecondMenu":
		if !p.InMenu {
			p.InMenu = true
			p.MenuEnteredMS = e.joyLifeNowMS()
		}
		out = map[string]any{"enteredTime": p.MenuEnteredMS}
	case "leaveSecondMenu":
		if !p.InMenu {
			return nil, Deny("joy life menu is not open")
		}
		p.InMenu = false
		p.MenuLeftMS = e.joyLifeNowMS()
		out = map[string]any{"leftTime": p.MenuLeftMS}
	case "startMeditate":
		if !p.Meditating {
			p.Meditating = true
			p.LastTickMS = e.joyLifeNowMS()
		}
		p.LastMeditateMS = e.joyLifeNowMS()
		out = e.joyLifeChange(p)
	case "getChangeData":
		out = map[string]any{"changeData": e.joyLifeChange(p)}
	}
	return out, writePrivate(actor, joyLifeStateKey, p)
}
