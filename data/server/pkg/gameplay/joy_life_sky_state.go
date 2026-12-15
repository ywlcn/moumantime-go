package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

// Sky repair uses population and promotion missions, not save-world buildings.
func (e *Engine) JoyLifeSkyRepairUpgrade(r *storage.Role, id int64) (any, error) {
	selected, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if id != JoyLifeCivilizationAgainActivityID || selected != id || Get(r, 16180) != id {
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
