package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// This private record has combat/items only; civilization.Missions is authoritative.
type joyCivilAdventure struct {
	Period int64
	Battle *JoyLifeFight
	Items  map[int64]int64
}

func joyCivilAdventureKey(id int64) string {
	return fmt.Sprintf("joy-life:civilization:%d:adventure:v1", id)
}
func (e *Engine) joyCivilAdventure(r *storage.Role, p *JoyLifeCivilization) (*joyCivilAdventure, error) {
	v, err := readPrivate[*joyCivilAdventure](r, joyCivilAdventureKey(p.ActivityID))
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != p.Period {
		v = &joyCivilAdventure{Period: p.Period, Items: map[int64]int64{}}
	}
	if v.Items == nil {
		v.Items = map[int64]int64{}
	}
	return v, nil
}
func (e *Engine) joyCivilAdventureContext(r *storage.Role, id int64) (*JoyLifeCivilization, *joyCivilAdventure, error) {
	selected, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return nil, nil, err
	}
	if (id != 816 && id != 817) || selected != id || Get(r, 16180) != id {
		return nil, nil, Deny("civilization is not current activity")
	}
	p, err := e.joyCivilState(r, id, false)
	if err != nil {
		return nil, nil, err
	}
	v, err := e.joyCivilAdventure(r, p)
	return p, v, err
}
func (e *Engine) joyCivilNextGrid(p *JoyLifeCivilization, mission, x, y int64) (*JoyLifeMission, *JoyLifeGrid, error) {
	m := p.Missions[mission]
	if m == nil || m.Finish {
		return nil, nil, Deny("civilization mission not active")
	}
	terrain, err := e.joyCivilTerrain(p, mission)
	if err != nil {
		return nil, nil, err
	}
	for _, g := range terrain {
		if g.EventID == 1000 {
			continue
		}
		done := false
		for _, seen := range m.Grids {
			if seen.X == g.X && seen.Y == g.Y && seen.EventID == g.EventID && seen.FinishStatus == 2 {
				done = true
				break
			}
		}
		if done {
			continue
		}
		if g.X != x || g.Y != y {
			return nil, nil, Deny("civilization event out of order")
		}
		return m, g, nil
	}
	return nil, nil, Deny("civilization event already complete")
}
func (e *Engine) JoyLifeCivilizationExplore(r *storage.Role, id, mission, x, y int64) (any, error) {
	p, v, err := e.joyCivilAdventureContext(r, id)
	if err != nil {
		return nil, err
	}
	m, g, err := e.joyCivilNextGrid(p, mission, x, y)
	if err != nil {
		return nil, err
	}
	if g.EventID == 2000 {
		m.Finish = true
		g.FinishStatus = 2
		m.Grids = append(m.Grids, g)
		return map[string]any{"missionInfo": m}, writePrivate(r, joyCivilKey(id), p)
	}
	row := e.joyCivilRow("JoylifeMissionEvent", p.Kind, g.EventID)
	if row == nil || (row.N("type") != 101 && row.N("type") != 102) {
		return nil, Deny("civilization exploration requires battle event")
	}
	if old := v.Battle; old != nil && !old.Claimed && old.Mission == mission && old.X == x && old.Y == y && (old.Won || len(old.Frames) == 0 || e.joyLifeNowMS() <= old.Frames[len(old.Frames)-1].Time) {
		old.preparePlayback()
		return map[string]any{"missionInfo": m, "npcObjectList": old.NPCs, "battleResultList": joyCivilPlaybackFrames(old, 0)}, nil
	}
	energy, err := e.joyCivilEnergy(r, p)
	if err != nil {
		return nil, err
	}
	if err = Spend(r, joyCivilEnergyForKind(p.Kind), 1); err != nil {
		return nil, err
	}
	prop, _ := e.joyCivilProperty(p)
	f := &JoyLifeFight{Mission: mission, Event: g.EventID, X: x, Y: y, PlayerID: r.ID, Attack: prop["attack"].(int64), Started: e.joyLifeNowMS(), Selected: 1, NPCs: []JoyLifeNPC{}, Frames: []JoyLifeFrame{}, Points: []JoyLifeBattlePoint{}}
	point := JoyLifeBattlePoint{PlayerHP: prop["hp"].(int64), EnemyHP: []int64{}}
	for _, raw := range strings.Split(fmt.Sprint(row["eventParameter"]), "|") {
		npcID, er := strconv.ParseInt(raw, 10, 64)
		if er != nil {
			return nil, Deny("invalid civilization NPC")
		}
		cfg := e.joyCivilRow("JoylifeMissionNpc", p.Kind, npcID)
		if cfg == nil {
			return nil, Deny("missing civilization NPC")
		}
		var hp, attack int64
		for _, a := range joyLifePairs(fmt.Sprint(cfg["attribute"]), "|", "=") {
			if a[0] == 1 {
				hp = a[1]
			}
			if a[0] == 2 {
				attack = a[1]
			}
		}
		if hp <= 0 || attack <= 0 {
			return nil, Deny("invalid civilization NPC attributes")
		}
		f.NPCs = append(f.NPCs, JoyLifeNPC{ID: int64(len(f.NPCs)) + 1, NPCID: npcID, MaxHP: hp, Attack: attack})
		point.EnemyHP = append(point.EnemyHP, hp)
	}
	if len(f.NPCs) == 0 || len(f.NPCs) > 20 {
		return nil, Deny("invalid civilization NPC count")
	}
	f.compute(point, 1, false)
	v.Battle = f
	if err = writePrivate(r, joyCivilEnergyKey(id), energy); err != nil {
		return nil, err
	}
	return map[string]any{"missionInfo": m, "npcObjectList": f.NPCs, "battleResultList": joyCivilPlaybackFrames(f, 0)}, writePrivate(r, joyCivilAdventureKey(id), v)
}

func (e *Engine) joyCivilGrantEvent(r *storage.Role, p *JoyLifeCivilization, v *joyCivilAdventure, energy *JoyLifeEnergy, raw string, award *Award) error {
	// Unknown original draw probabilities: the local rule grants listed bundles,
	// except a choice event selects only its explicitly chosen branch.
	for _, pair := range joyLifePairs(strings.ReplaceAll(raw, ";", "|"), "|", "=") {
		id, count := pair[0], pair[1]
		if count <= 0 {
			return Deny("invalid civilization reward")
		}
		if e.Config.Get("Item", id) != nil {
			if err := e.Grant(r, award, id, count); err != nil {
				return err
			}
			if (id == 173108 && p.Kind == 263) || (id == 177107 && p.Kind == 274) {
				if energy.Luck > 9007199254740991-count {
					return Deny("civilization luck overflow")
				}
				energy.Luck += count
			}
		} else {
			npc := e.joyCivilRow("JoylifeMissionNpc", p.Kind, id)
			if npc == nil || npc.N("attributeType") != 0 {
				return Deny("unknown civilization event token")
			}
			if v.Items[id] > 9007199254740991-count {
				return Deny("civilization token overflow")
			}
			v.Items[id] += count
		}
	}
	return nil
}

func (e *Engine) JoyLifeCivilizationEvent(r *storage.Role, op string, id, mission, x, y, option int64) (any, error) {
	p, v, err := e.joyCivilAdventureContext(r, id)
	if err != nil {
		return nil, err
	}
	m := p.Missions[mission]
	if m == nil {
		return nil, Deny("civilization mission not entered")
	}
	energy, err := e.joyCivilEnergy(r, p)
	if err != nil {
		return nil, err
	}
	award := NewAward()
	var out any
	if op == "subsectionGet" {
		if !m.Finish || option != 1 {
			return nil, Deny("civilization completion unavailable")
		}
		for _, n := range m.Subsections {
			if n == option {
				return nil, Deny("civilization completion already claimed")
			}
		}
		row := e.joyCivilRow("JoylifeMission", p.Kind, mission)
		if row == nil {
			return nil, Deny("civilization mission config missing")
		}
		if err = e.joyCivilGrantEvent(r, p, v, energy, fmt.Sprint(row["subsectionRewards"]), award); err != nil {
			return nil, err
		}
		m.Subsections = append(m.Subsections, option)
		out = map[string]any{"missionInfo": m, "item": joyLifeItems(&JoyLifePVE{Items: v.Items}), "awards": award}
	} else if op == "eventAwardGet" || op == "eventAwardAutoGet" {
		_, g, er := e.joyCivilNextGrid(p, mission, x, y)
		if er != nil {
			return nil, er
		}
		row := e.joyCivilRow("JoylifeMissionEvent", p.Kind, g.EventID)
		if row == nil {
			return nil, Deny("civilization event missing")
		}
		rewards := fmt.Sprint(row["rewards"])
		switch row.N("type") {
		case 101, 102:
			_, power := e.joyCivilProperty(p)
			f := v.Battle
			fought := f != nil && !f.Claimed && f.Won && f.Mission == mission && f.X == x && f.Y == y
			if option != 0 || (!fought && (row.N("jumpPower") <= 0 || power < row.N("jumpPower"))) {
				return nil, Deny("civilization battle victory required")
			}
			if fought {
				f.Claimed = true
			} else if err = Spend(r, joyCivilEnergyForKind(p.Kind), 1); err != nil {
				return nil, err
			}
		case 200:
			parts := strings.Split(rewards, ";")
			if option < 1 || option > 2 || int(option) > len(parts) {
				return nil, Deny("invalid civilization choice")
			}
			rewards = parts[option-1]
		case 300, 501:
			if option != 0 {
				return nil, Deny("civilization chest has no choice")
			}
		default:
			return nil, Deny("unsupported civilization event type")
		}
		if err = e.joyCivilGrantEvent(r, p, v, energy, rewards, award); err != nil {
			return nil, err
		}
		g.FinishStatus = 2
		m.Grids = append(m.Grids, g)
		out = map[string]any{"missionInfo": m, "item": joyLifeItems(&JoyLifePVE{Items: v.Items}), "missionBehaviorStatList": []any{}, "lastEnergyRecTime": energy.Anchor * 1000, "reward": award}
	} else {
		return nil, Deny("unsupported civilization event operation")
	}
	if err = writePrivate(r, joyCivilKey(id), p); err != nil {
		return nil, err
	}
	if err = writePrivate(r, joyCivilEnergyKey(id), energy); err != nil {
		return nil, err
	}
	return out, writePrivate(r, joyCivilAdventureKey(id), v)
}

func (e *Engine) JoyLifeCivilizationBattleBranch(r *storage.Role, op string, id, num, target int64) (any, error) {
	p, v, err := e.joyCivilAdventureContext(r, id)
	if err != nil {
		return nil, err
	}
	f := v.Battle
	if f == nil || f.Claimed || num <= f.BranchFloor || num < 1 || num > int64(len(f.Points)) {
		return nil, Deny("stale civilization battle branch")
	}
	point := joyLifePointCopy(f.Points[num-1])
	if point.PlayerHP <= 0 {
		return nil, Deny("civilization player defeated")
	}
	if target > 0 {
		valid := false
		for i, npc := range f.NPCs {
			if npc.ID == target && point.EnemyHP[i] > 0 {
				valid = true
			}
		}
		if !valid {
			return nil, Deny("invalid civilization living target")
		}
		f.Selected = target
	}
	skill := op == "battleOpenSkill"
	if skill {
		if joyCivilForge(p).Equipped[12] == nil || point.Anger < 100 {
			return nil, Deny("civilization skill unavailable")
		}
	} else if op != "battleNpcSelect" || target <= 0 {
		return nil, Deny("invalid civilization battle branch")
	}
	f.compute(point, num, skill)
	f.BranchFloor = num
	return map[string]any{"battleResultList": joyCivilPlaybackFrames(f, int(num-1))}, writePrivate(r, joyCivilAdventureKey(id), v)
}

// Civilization's saveWorldPve consumer compares atkTime directly with its
// elapsed battle clock. Keep absolute persisted times for retry deadlines and
// the shared 814 battle implementation; only the 263 wire projection is relative.
// Branches retain their original position on the same clock, not a new origin.
func joyCivilPlaybackFrames(f *JoyLifeFight, from int) []JoyLifeFrame {
	frames := append([]JoyLifeFrame{}, f.Frames[from:]...)
	for i := range frames {
		frames[i].Time -= f.Started
	}
	return frames
}

func joyCivilEnergyForKind(kind int64) int64 {
	if kind == 274 {
		return 177109
	}
	return joyCivilEnergyItem
}
