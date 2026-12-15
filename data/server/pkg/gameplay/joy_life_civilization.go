package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

const JoyLifeCivilizationActivityID int64 = 816
const JoyLifeCivilizationAgainActivityID int64 = 817

type JoyLifeCivilization struct {
	SectID, MountID, RoomID                                                                        int64
	Period, ActivityID, Kind, StateID, Practice, LastMS, LastMeditateMS, MenuEnteredMS, MenuLeftMS int64
	Meditating, InMenu                                                                             bool
	Buildings                                                                                      map[int64]bool
	Forge                                                                                          *JoyLifeForge
	LastUpgradeMS                                                                                  int64
	Missions                                                                                       map[int64]*JoyLifeMission
}

func JoyLifeCivilizationKind(id int64) int64 {
	if id == 816 {
		return 263
	}
	if id == 817 {
		return 274
	}
	return 0
}
func joyCivilKey(id int64) string { return fmt.Sprintf("joy-life:civilization:%d:v1", id) }

func (e *Engine) JoyLifeCivilizationUpgrade(r *storage.Role, id int64) (any, error) {
	selected, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if id != JoyLifeCivilizationActivityID || selected != id || Get(r, 16180) != id {
		return nil, Deny("civilization is not current activity")
	}
	p, err := e.joyCivilState(r, id, false)
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilSettle(p); err != nil {
		return nil, err
	}
	current := e.joyCivilRow("JoylifeState", p.Kind, p.StateID)
	var next gameconfig.Row
	for _, row := range e.Config.Tables["JoylifeState"] {
		if row.N("activity_type") == p.Kind && row.N("lv") > current.N("lv") && (next == nil || row.N("lv") < next.N("lv")) {
			next = row
		}
	}
	if next == nil {
		return nil, Deny("civilization maximum state")
	}
	if p.LastUpgradeMS == e.joyLifeNowMS() {
		return nil, Deny("civilization upgrade already processed")
	}
	cost, er := strconv.ParseInt(fmt.Sprint(current["needItem"]), 10, 64)
	if er != nil || cost < 0 || p.Practice < cost {
		return nil, Deny("insufficient civilization practice")
	}
	if build := current.N("buildId"); build > 0 && !p.Buildings[build] {
		return nil, Deny("civilization latest building locked")
	}
	_, power := e.joyCivilProperty(p)
	if current.N("stateType") != next.N("stateType") && power < current.N("minXianLi") {
		return nil, Deny("insufficient civilization power")
	}
	for _, pair := range joyLifePairs(fmt.Sprint(current["consumeItem"]), "|", "=") {
		m := p.Missions[pair[0]]
		done := m != nil && m.Finish
		if m != nil {
			for _, g := range m.Grids {
				if g.EventID == pair[1] && g.FinishStatus == 2 {
					done = true
				}
			}
		}
		if !done {
			return nil, Deny("civilization promotion event incomplete")
		}
	}
	p.Practice -= cost
	p.StateID = next.N("id")
	p.LastUpgradeMS = e.joyLifeNowMS()
	property, _ := e.joyCivilProperty(p)
	pending := any(map[string]any{"equipmentId": int64(0)})
	if f := joyCivilForge(p); f.Pending != nil {
		pending = f.Pending
	}
	out := map[string]any{"result": true, "stateId": p.StateID, "practiceVal": p.Practice, "practiceSpeed": e.joyCivilSpeed(p), "breakFailTime": int64(0), "subPracticeVal": cost, "tripodEquipment": pending, "attrList": property["attrList"]}
	return out, writePrivate(r, joyCivilKey(id), p)
}
func (e *Engine) joyCivilRow(table string, kind, id int64) gameconfig.Row {
	for _, r := range e.Config.Tables[table] {
		if r.N("activity_type") == kind && r.N("id") == id {
			return r
		}
	}
	return nil
}
func (e *Engine) joyCivilState(r *storage.Role, id int64, create bool) (*JoyLifeCivilization, error) {
	kind := JoyLifeCivilizationKind(id)
	if kind == 0 || !e.JoyLifePublished(r) {
		return nil, Deny("civilization activity locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		return nil, Deny("civilization outside active period")
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(id))
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != start {
		if !create {
			return nil, Deny("civilization not entered")
		}
		var first gameconfig.Row
		for _, v := range e.Config.Tables["JoylifeState"] {
			if v.N("activity_type") == kind && (first == nil || v.N("lv") < first.N("lv")) {
				first = v
			}
		}
		if first == nil {
			return nil, Deny("civilization state config missing")
		}
		p = &JoyLifeCivilization{Period: start, ActivityID: id, Kind: kind, StateID: first.N("id"), LastMS: e.joyLifeNowMS(), Buildings: map[int64]bool{}, Missions: map[int64]*JoyLifeMission{}}
	}
	if p.Kind != kind || p.ActivityID != id || e.joyCivilRow("JoylifeState", kind, p.StateID) == nil {
		return nil, Deny("civilization state mismatch")
	}
	return p, nil
}
func (e *Engine) joyCivilSpeed(p *JoyLifeCivilization) int64 {
	base := e.joyCivilRow("JoylifeState", p.Kind, p.StateID).N("practiceSpeed")
	add := int64(0)
	if (p.Kind == 263 || p.Kind == 274) && p.MountID > 0 {
		if job := e.joyCivilRow("JoylifePeak", p.Kind, p.MountID); job != nil {
			add += job.N("attributeAdd")
		}
	}
	for _, b := range e.Config.Tables["JoylifeSaveWorldBuild"] {
		if p.Kind == 263 && b.N("activity_type") == p.Kind && p.Buildings[b.N("buildId")] {
			add += b.N("attributeAdd")
		}
	}
	return base + (base*add+999)/1000
}
func (e *Engine) joyCivilSettle(p *JoyLifeCivilization) error {
	if !p.Meditating {
		return nil
	}
	now := e.joyLifeNowMS()
	cycles := (now - p.LastMS) / 60000
	if cycles <= 0 {
		return nil
	}
	speed := e.joyCivilSpeed(p)
	if speed <= 0 || p.Practice < 0 || cycles > (9007199254740991-p.Practice)/speed {
		return Deny("civilization practice overflow")
	}
	p.Practice += cycles * speed
	p.LastMS += cycles * 60000
	return nil
}
func (e *Engine) joyCivilChange(p *JoyLifeCivilization) map[string]any {
	_, power := e.joyCivilProperty(p)
	f := joyCivilForge(p)
	f.MaxPower = max(f.MaxPower, power)
	return map[string]any{"practiceVal": p.Practice, "practiceSpeed": e.joyCivilSpeed(p), "lastMeditateTime": p.LastMeditateMS, "powerVal": power, "maxPowerVal": f.MaxPower}
}
func (e *Engine) JoyLifeCivilizationCommand(r *storage.Role, op string, id int64) (any, error) {
	if id == 817 {
		if err := e.joySkyEntryProject(r); err != nil {
			return nil, err
		}
	}
	if id == 816 {
		if err := e.joyCivilEntryProject(r); err != nil {
			return nil, err
		}
	}
	start, end, showEnd := e.activityPeriod()
	if id == 817 && e.Sec() >= end && e.Sec() < showEnd {
		return e.joySkyDisplayCommand(r, op, start, end)
	}
	if id == 816 && op == "getUserDataForEnterActivity" && e.Sec() >= end && e.Sec() < showEnd {
		return e.joyCivilDisplayUserData(r, start)
	}
	p, err := e.joyCivilState(r, id, op == "getUserDataForEnterActivity")
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilSettle(p); err != nil {
		return nil, err
	}
	var out any
	switch op {
	case "getUserDataForEnterActivity":
		if p.Kind == 274 && p.SectID == 0 {
			p.SectID = r.ID%4 + 301
		}
		if p.Kind == 263 && p.SectID == 0 {
			p.SectID = r.ID%4 + 101
		}
		if err = writePrivate(r, "joy-life:civilization:selected", id); err != nil {
			return nil, err
		}
		r.Set(16180, id)
		for key := range r.Attributes {
			n, er := strconv.ParseInt(key, 10, 64)
			if er == nil && n%100000 == 26180 {
				r.Set(n, p.Buildings[n/100000])
			}
		}
		for build, unlocked := range p.Buildings {
			r.Set(Key(26180, build), unlocked)
		}
		energy, er := e.joyCivilEnergy(r, p)
		if er != nil {
			return nil, er
		}
		r.Set(19180, energy.Used)
		r.Set(7180, joyCivilForge(p).Draws)
		worn, er := e.joyCivilClientCounter(r, "HasEquipment")
		if er != nil {
			return nil, er
		}
		r.Set(20180, worn == 1)
		u := e.joyCivilChange(p)
		u["lastEnergyRecTime"] = energy.Anchor * 1000
		u["luckPoint"] = energy.Luck
		u["stateId"] = p.StateID
		u["lastBreakFailTime"] = int64(0)
		u["missionInfoList"] = joyLifeMissionList(&JoyLifePractice{PVE: &JoyLifePVE{Missions: p.Missions}})
		u["equipmentList"] = e.joyCivilEquipmentList(p)
		u["item"] = []any{}
		if p.Kind == 263 || p.Kind == 274 {
			adventure, er := e.joyCivilAdventure(r, p)
			if er != nil {
				return nil, er
			}
			u["item"] = joyLifeItems(&JoyLifePVE{Items: adventure.Items})
		}
		u["behaviorDataList"] = []any{}
		u["property"], _ = e.joyCivilProperty(p)
		for _, k := range []string{"activityScore"} {
			u[k] = int64(0)
		}
		u["lockUnionId"] = Get(r, 1052)
		u["sectId"] = p.SectID
		u["mountId"] = p.MountID
		u["roomId"] = p.RoomID
		f := joyCivilForge(p)
		u["tripodLv"] = f.Level
		u["tripodExp"] = f.Exp
		u["score"] = f.Score
		u["drawTimes"] = f.Draws
		u["tripodEquipment"] = map[string]any{"equipmentId": int64(0)}
		if f.Pending != nil {
			u["tripodEquipment"] = f.Pending
		}
		out = map[string]any{"userData": u}
	case "startMeditate":
		if !p.Meditating {
			p.Meditating = true
			p.LastMS = e.joyLifeNowMS()
		}
		p.LastMeditateMS = e.joyLifeNowMS()
		out = e.joyCivilChange(p)
	case "getChangeData":
		out = map[string]any{"changeData": e.joyCivilChange(p)}
	case "enterSecondMenu":
		if !p.InMenu {
			p.InMenu = true
			p.MenuEnteredMS = e.joyLifeNowMS()
		}
		out = map[string]any{"enteredTime": p.MenuEnteredMS}
	case "leaveSecondMenu":
		if !p.InMenu {
			return nil, Deny("civilization menu not open")
		}
		p.InMenu = false
		p.MenuLeftMS = e.joyLifeNowMS()
		out = map[string]any{"leftTime": p.MenuLeftMS}
	default:
		return nil, Deny("unsupported civilization practice operation")
	}
	if err = writePrivate(r, joyCivilKey(id), p); err != nil {
		return nil, err
	}
	return out, nil
}

// consumeItem on this table is a mission/event condition map, not inventory.
// The local unlock rule keeps accumulated practice; stateUpgrade owns spending.
func (e *Engine) JoyLifeCivilizationBuild(r *storage.Role, build int64) (map[string]any, error) {
	id, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if Get(r, 16180) != id {
		return nil, Deny("civilization is not current activity")
	}
	p, err := e.joyCivilState(r, id, false)
	if err != nil {
		return nil, err
	}
	if p.Kind != 263 {
		return nil, Deny("civilization building unavailable for this activity")
	}
	if err = e.joyCivilSettle(p); err != nil {
		return nil, err
	}
	if p.Buildings[build] {
		return nil, Deny("civilization building already unlocked")
	}
	var row gameconfig.Row
	for _, b := range e.Config.Tables["JoylifeSaveWorldBuild"] {
		if b.N("activity_type") == p.Kind && b.N("buildId") == build {
			row = b
			break
		}
	}
	state := e.joyCivilRow("JoylifeState", p.Kind, p.StateID)
	if row == nil || state.N("buildId") != build {
		return nil, Deny("civilization building state unavailable")
	}
	need, er := strconv.ParseInt(fmt.Sprint(state["needItem"]), 10, 64)
	if er != nil || need < 0 || p.Practice < need {
		return nil, Deny("civilization practice threshold not reached")
	}
	_, power := e.joyCivilProperty(p)
	if power < state.N("minXianLi") {
		return nil, Deny("civilization power threshold not reached")
	}
	for _, pair := range joyLifePairs(fmt.Sprint(row["consumeItem"]), "|", "=") {
		m := p.Missions[pair[0]]
		done := m != nil && m.Finish
		if m != nil {
			for _, g := range m.Grids {
				if g.EventID == pair[1] && g.FinishStatus == 2 {
					done = true
				}
			}
		}
		if !done {
			return nil, Deny("civilization promotion event incomplete")
		}
	}
	p.Buildings[build] = true
	r.Set(Key(26180, build), true)
	if err = writePrivate(r, joyCivilKey(id), p); err != nil {
		return nil, err
	}
	return e.joyCivilChange(p), nil
}
