package gameplay

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

func joyCivilForge(p *JoyLifeCivilization) *JoyLifeForge {
	if p.Forge == nil {
		p.Forge = &JoyLifeForge{Level: 1, Equipped: map[int64]*JoyLifeEquipment{}}
	}
	if p.Forge.Equipped == nil {
		p.Forge.Equipped = map[int64]*JoyLifeEquipment{}
	}
	return p.Forge
}
func (e *Engine) joyCivilConfig(table, field string, id int64, kind int64) gameconfig.Row {
	for _, r := range e.Config.Tables[table] {
		if r.N("activity_type") == kind && r.N(field) == id {
			return r
		}
	}
	return nil
}
func (e *Engine) joyCivilEquipmentList(p *JoyLifeCivilization) []any {
	e.joyCivilRefreshPendingDifference(p)
	f := joyCivilForge(p)
	keys := []int64{}
	for k := range f.Equipped {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := []any{}
	for _, k := range keys {
		out = append(out, f.Equipped[k])
	}
	return out
}
func (e *Engine) joyCivilProperty(p *JoyLifeCivilization) (map[string]any, int64) {
	attack := e.joyCivilRow("JoylifeState", p.Kind, p.StateID).N("attributeAdd")
	hp := attack * 10
	for _, equip := range joyCivilForge(p).Equipped {
		row := e.joyCivilConfig("JoylifeEquipment", "id", equip.EquipmentID, p.Kind)
		if row == nil {
			continue
		}
		mult := map[int64]int64{1: 1000, 2: 1000}
		for _, up := range e.Config.Tables["JoylifeUpgrade"] {
			if up.N("activity_type") == p.Kind && up.N("type") == 101 && up.N("level") == equip.BaseLv {
				for _, v := range joyLifePairs(fmt.Sprint(up["upgradeAtt"]), "|", "=") {
					mult[v[0]] = v[1]
				}
				break
			}
		}
		for _, v := range joyLifePairs(fmt.Sprint(row["attribute"]), "|", "=") {
			value := v[1] * mult[v[0]] / 1000
			if v[0] == 1 {
				hp += value
			}
			if v[0] == 2 {
				attack += value
			}
		}
	}
	// Local rating preserves bare realm power and scales earned gear for event thresholds.
	base := e.joyCivilRow("JoylifeState", p.Kind, p.StateID).N("attributeAdd")
	power := base + 20*(attack-base) + 2*(hp-base*10)
	return map[string]any{"attack": attack, "hp": hp, "attrList": []any{map[string]any{"attrId": int64(1), "attrValue": hp}, map[string]any{"attrId": int64(2), "attrValue": attack}, map[string]any{"attrId": int64(5), "attrValue": int64(0)}}}, power
}
func (e *Engine) JoyLifeCivilizationEquipmentCommand(actor *storage.Role, op string, activityID, equipmentID int64) (any, error) {
	if (activityID != JoyLifeCivilizationActivityID && activityID != JoyLifeCivilizationAgainActivityID) || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	selected, err := readPrivate[int64](actor, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if selected != activityID || Get(actor, 16180) != activityID {
		return nil, Deny("civilization equipment wrong context")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life equipment outside active period")
	}
	p, err := e.joyCivilState(actor, activityID, false)
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilSettle(p); err != nil {
		return nil, err
	}
	energy, err := e.joyCivilEnergy(actor, p)
	if err != nil {
		return nil, err
	}
	f := joyCivilForge(p)
	row := e.joyCivilConfig("JoylifeTripod", "level", f.Level, p.Kind)
	if row == nil {
		return nil, Deny("joy life forge configuration missing")
	}
	var out any
	switch op {
	case "tripodDraw":
		if f.Pending != nil && f.Pending.EquipmentID > 0 {
			return nil, Deny("resolve pending equipment first")
		}
		cost := row.N("extractConsume")
		if cost <= 0 || energy.Luck < cost {
			return nil, Deny("insufficient luck")
		}
		if f.Draws >= 9007199254740990 {
			return nil, Deny("draw counter overflow")
		}
		seed := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d", actor.Account, p.Period, f.Draws)))
		quality := joyLifePick(joyLifePairs(fmt.Sprint(row["qualityWeight"]), "|", ";"), binary.LittleEndian.Uint64(seed[0:8]))
		kind := joyLifePick(joyLifePairs(fmt.Sprint(row["typeRandom"]), "|", ";"), binary.LittleEndian.Uint64(seed[8:16]))
		level := joyLifePick(joyLifePairs(fmt.Sprint(row["levelRandom"]), "|", ";"), binary.LittleEndian.Uint64(seed[16:24]))
		choices := []gameconfig.Row{}
		for _, r := range e.Config.Tables["JoylifeEquipment"] {
			if r.N("activity_type") == p.Kind && r.N("quality") == quality && r.N("type") == kind {
				choices = append(choices, r)
			}
		}
		if len(choices) == 0 || level <= 0 {
			return nil, Deny("invalid equipment draw configuration")
		}
		sort.Slice(choices, func(i, j int) bool { return choices[i].N("id") < choices[j].N("id") })
		picked := choices[binary.LittleEndian.Uint64(seed[24:])%uint64(len(choices))]
		f.Pending = &JoyLifeEquipment{EquipmentID: picked.N("id"), BaseLv: level, AttrAdvanceList: []any{}}
		drawItem := int64(173108)
		if p.Kind == 274 {
			drawItem = 177107
		}
		if held := min(cost, Get(actor, Key(13005, drawItem))); held > 0 {
			if err = Spend(actor, drawItem, held); err != nil {
				return nil, err
			}
		}
		energy.Luck -= cost
		f.Draws++
		f.Score++
		out = map[string]any{"equipment": f.Pending, "luckPoint": energy.Luck, "score": f.Score, "drawTimes": f.Draws}
	case "equipmentRecycle":
		if f.Pending == nil || equipmentID <= 0 || f.Pending.EquipmentID != equipmentID {
			return nil, Deny("equipment is not pending")
		}
		// Original UI recovery helper returns the matched quality key itself.
		eq := e.joyCivilConfig("JoylifeEquipment", "id", equipmentID, p.Kind)
		if eq == nil {
			return nil, Deny("equipment configuration missing")
		}
		gain := eq.N("quality")
		if gain <= 0 || f.Exp > 9007199254740991-gain {
			return nil, Deny("forge experience overflow")
		}
		f.Exp += gain
		f.Pending = nil
		out = map[string]any{"tripodExp": f.Exp}
	case "equipmentReplace":
		if f.Pending == nil || equipmentID <= 0 || f.Pending.EquipmentID != equipmentID {
			return nil, Deny("equipment is not pending")
		}
		eq := e.joyCivilConfig("JoylifeEquipment", "id", equipmentID, p.Kind)
		if eq == nil {
			return nil, Deny("equipment configuration missing")
		}
		previous := f.Equipped[eq.N("type")]
		f.Equipped[eq.N("type")] = f.Pending
		f.Pending = previous
		prop, power := e.joyCivilProperty(p)
		f.MaxPower = max(f.MaxPower, power)
		pending := f.Pending
		if pending == nil {
			pending = &JoyLifeEquipment{AttrAdvanceList: []any{}}
		}
		out = map[string]any{"tripodEquipment": pending, "property": prop, "powerVal": power, "equipmentList": e.joyCivilEquipmentList(p)}
	case "tripodUpgrade":
		next := e.joyCivilConfig("JoylifeTripod", "level", f.Level+1, p.Kind)
		cost, _ := strconv.ParseInt(fmt.Sprint(row["needItem"]), 10, 64)
		if next == nil || p.StateID < next.N("stateLimit") || cost <= 0 || f.Exp < cost {
			return nil, Deny("forge upgrade requirements not met")
		}
		f.Exp -= cost
		f.Level++
		out = map[string]any{"tripodLv": f.Level, "tripodExp": f.Exp}
	default:
		return nil, Deny("unsupported equipment operation")
	}
	e.joyCivilRefreshPendingDifference(p)
	if err = writePrivate(actor, joyCivilEnergyKey(activityID), energy); err != nil {
		return nil, err
	}
	return out, writePrivate(actor, joyCivilKey(activityID), p)
}

// The preview compares the same power formula used by actual equipmentReplace.
// Copy the slot map so previewing cannot equip or alter any owned item.
func (e *Engine) joyCivilRefreshPendingDifference(p *JoyLifeCivilization) {
	f := joyCivilForge(p)
	if f.Pending == nil {
		return
	}
	row := e.joyCivilConfig("JoylifeEquipment", "id", f.Pending.EquipmentID, p.Kind)
	if row == nil {
		f.Pending.DiffPowerVal = 0
		return
	}
	_, before := e.joyCivilProperty(p)
	copyP := *p
	copyF := *f
	copyF.Equipped = map[int64]*JoyLifeEquipment{}
	for k, v := range f.Equipped {
		copyF.Equipped[k] = v
	}
	copyF.Equipped[row.N("type")] = f.Pending
	copyP.Forge = &copyF
	_, after := e.joyCivilProperty(&copyP)
	f.Pending.DiffPowerVal = after - before
}
