package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type JoyLifeBehavior struct {
	Mission int64 `json:"missionId" msgpack:"missionId"`
	Type    int64 `json:"behaviorType" msgpack:"behaviorType"`
	Param   int64 `json:"behaviorParam" msgpack:"behaviorParam"`
	Count   int64 `json:"count" msgpack:"count"`
}

func joyLifeBehaviorAdd(v *JoyLifePVE, mission, kind, param, count int64) {
	if v.Behaviors == nil {
		v.Behaviors = map[string]*JoyLifeBehavior{}
	}
	key := fmt.Sprintf("%d/%d/%d", mission, kind, param)
	if v.Behaviors[key] == nil {
		v.Behaviors[key] = &JoyLifeBehavior{Mission: mission, Type: kind, Param: param}
	}
	v.Behaviors[key].Count += count
}
func joyLifeBehaviors(v *JoyLifePVE) []any {
	keys := []string{}
	for k := range v.Behaviors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []any{}
	for _, k := range keys {
		out = append(out, v.Behaviors[k])
	}
	return out
}
func joyLifeItems(v *JoyLifePVE) []any {
	keys := []int64{}
	for id := range v.Items {
		keys = append(keys, id)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := []any{}
	for _, id := range keys {
		out = append(out, map[string]any{"itemId": id, "num": v.Items[id]})
	}
	return out
}
func (e *Engine) joyLifeGrantEvent(actor *storage.Role, p *JoyLifePractice, energy *JoyLifeEnergy, mission int64, raw string, award *Award) error {
	v := joyLifePVE(p)
	if v.Items == nil {
		v.Items = map[int64]int64{}
	}
	for _, pair := range joyLifePairs(strings.ReplaceAll(raw, ";", "|"), "|", "=") {
		id, count := pair[0], pair[1]
		if count <= 0 {
			return Deny("invalid event reward")
		}
		if e.Config.Get("Item", id) != nil {
			if err := e.Grant(actor, award, id, count); err != nil {
				return err
			}
			if id == 155007 {
				if energy.Luck > 9007199254740991-count {
					return Deny("event luck overflow")
				}
				energy.Luck += count
			}
		} else {
			npc := e.joyLifeConfig("JoylifeMissionNpc", "id", id)
			if npc == nil || npc.N("attributeType") != 0 {
				return Deny("unknown event token")
			}
			if v.Items[id] > 9007199254740991-count {
				return Deny("event item overflow")
			}
			v.Items[id] += count
			joyLifeBehaviorAdd(v, mission, 402, id, count)
		}
	}
	return nil
}
func (e *Engine) JoyLifeEventCommand(actor *storage.Role, op string, activityID, missionID, x, y, option int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life event outside active period")
	}
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, err
	}
	if err = e.joyLifeSettle(p); err != nil {
		return nil, err
	}
	v := joyLifePVE(p)
	m := v.Missions[missionID]
	if m == nil {
		return nil, Deny("mission not entered")
	}
	energy, err := e.joyLifeEnergy(actor, p)
	if err != nil {
		return nil, err
	}
	award := NewAward()
	var out any
	if op == "subsectionGet" {
		if option != 1 || !m.Finish {
			return nil, Deny("mission completion reward unavailable")
		}
		for _, claimed := range m.Subsections {
			if claimed == option {
				return nil, Deny("mission reward already claimed")
			}
		}
		row := e.joyLifeConfig("JoylifeMission", "id", missionID)
		if row == nil {
			return nil, Deny("mission configuration missing")
		}
		if err = e.joyLifeGrantEvent(actor, p, energy, missionID, fmt.Sprint(row["subsectionRewards"]), award); err != nil {
			return nil, err
		}
		m.Subsections = append(m.Subsections, option)
		out = map[string]any{"missionInfo": m, "item": joyLifeItems(v), "awards": award}
	} else if op == "eventAwardGet" || op == "eventAwardAutoGet" {
		if m.Finish {
			return nil, Deny("mission already complete")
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
		if target == nil {
			return nil, Deny("unknown event grid")
		}
		for _, g := range m.Grids {
			if g.X == x && g.Y == y {
				target = g
				if g.FinishStatus == 2 {
					return nil, Deny("event already claimed")
				}
				break
			}
		}
		row := e.joyLifeConfig("JoylifeMissionEvent", "id", target.EventID)
		if row == nil {
			return nil, Deny("event configuration missing")
		}
		kind := row.N("type")
		rewards := fmt.Sprint(row["rewards"])
		switch kind {
		case 200:
			parts := strings.Split(rewards, ";")
			if option < 1 || option > 2 || int(option) > len(parts) {
				return nil, Deny("invalid event option")
			}
			rewards = parts[option-1]
		case 300:
			if option != 0 {
				return nil, Deny("reward event has no option")
			}
		case 401, 402:
			parts := strings.Split(fmt.Sprint(row["eventParameter"]), "|")
			if len(parts) < 2 {
				return nil, Deny("invalid task configuration")
			}
			first, _ := strconv.ParseInt(parts[0], 10, 64)
			second, _ := strconv.ParseInt(parts[1], 10, 64)
			param, need := first, second
			if kind == 402 {
				param, need = second, first
			}
			count := int64(0)
			for _, b := range v.Behaviors {
				if b.Mission == missionID && b.Type == kind && b.Param == param {
					count = b.Count
				}
			}
			if option != 0 || need <= 0 || count < need {
				return nil, Deny("event task incomplete")
			}
		case 101, 102:
			_, power := e.joyLifeProperty(p)
			fought := v.Battle != nil && !v.Battle.Claimed && v.Battle.Won && v.Battle.Mission == missionID && v.Battle.X == x && v.Battle.Y == y
			if option != 0 || (!fought && (power < row.N("jumpPower") || row.N("jumpPower") <= 0)) {
				return nil, Deny("battle cannot be skipped at current power")
			}
			if !fought {
				if err = Spend(actor, joyLifeEnergyItem, 1); err != nil {
					return nil, err
				}
			} else {
				v.Battle.Claimed = true
			}
			for _, s := range strings.Split(fmt.Sprint(row["eventParameter"]), "|") {
				id, _ := strconv.ParseInt(s, 10, 64)
				npc := e.joyLifeConfig("JoylifeMissionNpc", "id", id)
				if npc == nil {
					return nil, Deny("battle NPC configuration missing")
				}
				joyLifeBehaviorAdd(v, missionID, 401, npc.N("smallType"), 1)
			}
		default:
			return nil, Deny("unsupported event type")
		}
		if err = e.joyLifeGrantEvent(actor, p, energy, missionID, rewards, award); err != nil {
			return nil, err
		}
		if target.FinishStatus == 0 {
			m.Grids = append(m.Grids, target)
		}
		target.FinishStatus = 2
		out = map[string]any{"missionInfo": m, "missionBehaviorStatList": joyLifeBehaviors(v), "item": joyLifeItems(v), "lastEnergyRecTime": energy.Anchor * 1000, "reward": award}
	} else {
		return nil, Deny("unsupported joy life event operation")
	}
	if err = writePrivate(actor, "joy-life:energy:v1", energy); err != nil {
		return nil, err
	}
	return out, writePrivate(actor, joyLifeStateKey, p)
}
