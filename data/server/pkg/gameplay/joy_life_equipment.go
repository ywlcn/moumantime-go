package gameplay

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type JoyLifeEquipment struct {
	DiffPowerVal    int64 `json:"diffPowerVal" msgpack:"diffPowerVal"`
	EquipmentID     int64 `json:"equipmentId" msgpack:"equipmentId"`
	BaseLv          int64 `json:"baseLv" msgpack:"baseLv"`
	AttrAdvanceList []any `json:"attrAdvanceList" msgpack:"attrAdvanceList"`
}
type JoyLifeForge struct {
	Level, Exp, Draws, Score, MaxPower int64
	Pending                            *JoyLifeEquipment
	Equipped                           map[int64]*JoyLifeEquipment
}

func joyLifeForge(p *JoyLifePractice) *JoyLifeForge {
	if p.Forge == nil {
		p.Forge = &JoyLifeForge{Level: 1, Equipped: map[int64]*JoyLifeEquipment{}}
	}
	if p.Forge.Equipped == nil {
		p.Forge.Equipped = map[int64]*JoyLifeEquipment{}
	}
	return p.Forge
}
func (e *Engine) joyLifeConfig(table, field string, id int64) gameconfig.Row {
	for _, r := range e.Config.Tables[table] {
		if r.N("activity_type") == 220 && r.N(field) == id {
			return r
		}
	}
	return nil
}
func joyLifePairs(raw, rowSep, colSep string) [][2]int64 {
	var out [][2]int64
	for _, part := range strings.Split(raw, rowSep) {
		v := strings.Split(part, colSep)
		if len(v) != 2 {
			continue
		}
		a, er := strconv.ParseInt(v[0], 10, 64)
		b, er2 := strconv.ParseInt(v[1], 10, 64)
		if er == nil && er2 == nil {
			out = append(out, [2]int64{a, b})
		}
	}
	return out
}
func joyLifePick(pairs [][2]int64, seed uint64) int64 {
	total := int64(0)
	for _, p := range pairs {
		if p[1] > 0 {
			total += p[1]
		}
	}
	if total <= 0 {
		return 0
	}
	n := int64(seed % uint64(total))
	for _, p := range pairs {
		if p[1] > 0 {
			if n < p[1] {
				return p[0]
			}
			n -= p[1]
		}
	}
	return 0
}
func (e *Engine) joyLifeEquipmentList(p *JoyLifePractice) []any {
	e.joyLifeRefreshPendingDifference(p)
	f := joyLifeForge(p)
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
func (e *Engine) joyLifeProperty(p *JoyLifePractice) (map[string]any, int64) {
	attack := e.joyLifeStateRow(p.StateID).N("attributeAdd")
	hp := attack * 10
	for _, equip := range joyLifeForge(p).Equipped {
		row := e.joyLifeConfig("JoylifeEquipment", "id", equip.EquipmentID)
		if row == nil {
			continue
		}
		mult := map[int64]int64{1: 1000, 2: 1000}
		for _, up := range e.Config.Tables["JoylifeUpgrade"] {
			if up.N("activity_type") == 220 && up.N("type") == 101 && up.N("level") == equip.BaseLv {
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
	base := e.joyLifeStateRow(p.StateID).N("attributeAdd")
	power := base + 20*(attack-base) + 2*(hp-base*10)
	return map[string]any{"attack": attack, "hp": hp, "attrList": []any{map[string]any{"attrId": int64(1), "attrValue": hp}, map[string]any{"attrId": int64(2), "attrValue": attack}}}, power
}
func (e *Engine) JoyLifeEquipmentCommand(actor *storage.Role, op string, activityID, equipmentID int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life equipment outside active period")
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
	f := joyLifeForge(p)
	row := e.joyLifeConfig("JoylifeTripod", "level", f.Level)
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
			if r.N("activity_type") == 220 && r.N("quality") == quality && r.N("type") == kind {
				choices = append(choices, r)
			}
		}
		if len(choices) == 0 || level <= 0 {
			return nil, Deny("invalid equipment draw configuration")
		}
		sort.Slice(choices, func(i, j int) bool { return choices[i].N("id") < choices[j].N("id") })
		picked := choices[binary.LittleEndian.Uint64(seed[24:])%uint64(len(choices))]
		f.Pending = &JoyLifeEquipment{EquipmentID: picked.N("id"), BaseLv: level, AttrAdvanceList: []any{}}
		if held := min(cost, Get(actor, Key(13005, 155007))); held > 0 {
			if err = Spend(actor, 155007, held); err != nil {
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
		eq := e.joyLifeConfig("JoylifeEquipment", "id", equipmentID)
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
		eq := e.joyLifeConfig("JoylifeEquipment", "id", equipmentID)
		if eq == nil {
			return nil, Deny("equipment configuration missing")
		}
		previous := f.Equipped[eq.N("type")]
		f.Equipped[eq.N("type")] = f.Pending
		f.Pending = previous
		prop, power := e.joyLifeProperty(p)
		f.MaxPower = max(f.MaxPower, power)
		pending := f.Pending
		if pending == nil {
			pending = &JoyLifeEquipment{AttrAdvanceList: []any{}}
		}
		out = map[string]any{"tripodEquipment": pending, "property": prop, "powerVal": power, "equipmentList": e.joyLifeEquipmentList(p)}
	case "tripodUpgrade":
		next := e.joyLifeConfig("JoylifeTripod", "level", f.Level+1)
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
	e.joyLifeRefreshPendingDifference(p)
	if err = writePrivate(actor, "joy-life:energy:v1", energy); err != nil {
		return nil, err
	}
	return out, writePrivate(actor, joyLifeStateKey, p)
}

// The preview compares the same power formula used by actual equipmentReplace.
// Copy the slot map so previewing cannot equip or alter any owned item.
func (e *Engine) joyLifeRefreshPendingDifference(p *JoyLifePractice) {
	f := joyLifeForge(p)
	if f.Pending == nil {
		return
	}
	row := e.joyLifeConfig("JoylifeEquipment", "id", f.Pending.EquipmentID)
	if row == nil {
		f.Pending.DiffPowerVal = 0
		return
	}
	_, before := e.joyLifeProperty(p)
	copyP := *p
	copyF := *f
	copyF.Equipped = map[int64]*JoyLifeEquipment{}
	for k, v := range f.Equipped {
		copyF.Equipped[k] = v
	}
	copyF.Equipped[row.N("type")] = f.Pending
	copyP.Forge = &copyF
	_, after := e.joyLifeProperty(&copyP)
	f.Pending.DiffPowerVal = after - before
}
