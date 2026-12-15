package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const joyCivilEnergyItem int64 = 173112

func joyCivilEnergyKey(id int64) string { return fmt.Sprintf("joy-life:civil-energy:%d:v1", id) }

func (e *Engine) joyCivilEnergy(r *storage.Role, p *JoyLifeCivilization) (*JoyLifeEnergy, error) {
	// Original Item177109 is the 274 energy, isolated from 263.
	itemID := joyCivilEnergyItem
	if p.Kind == 274 {
		itemID = 177109
	} else if p.Kind != 263 {
		return nil, Deny("unknown civilization kind")
	}
	row := e.Config.Get("Item", itemID)
	if row == nil || row.N("effect") != 11 {
		return nil, Deny("civilization energy configuration missing")
	}
	params := row.A("effect_param")
	if len(params) != 4 {
		return nil, Deny("civilization energy configuration invalid")
	}
	interval, cap, step := gameconfig.Number(params[0]), gameconfig.Number(params[1]), gameconfig.Number(params[3])
	if interval <= 0 || cap <= 0 || step <= 0 {
		return nil, Deny("civilization energy configuration invalid")
	}
	v, err := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(p.ActivityID))
	if err != nil {
		return nil, err
	}
	now, count := e.Sec(), Get(r, Key(13005, itemID))
	if v == nil || v.Period != p.Period {
		v = &JoyLifeEnergy{Period: p.Period, Anchor: now}
		if count < cap {
			if err = e.Grant(r, NewAward(), itemID, cap-count); err != nil {
				return nil, err
			}
		}
	} else if now > v.Anchor {
		if count >= cap {
			v.Anchor = now
		} else if cycles := (now - v.Anchor) / interval; cycles > 0 {
			n := min(cap-count, cycles*step)
			if err = e.Grant(r, NewAward(), itemID, n); err != nil {
				return nil, err
			}
			v.Anchor += cycles * interval
		}
	}
	r.Set(Key(4005, itemID), v.Anchor)
	return v, writePrivate(r, joyCivilEnergyKey(p.ActivityID), v)
}

func (e *Engine) JoyLifeCivilizationEnergyUse(r *storage.Role, id, count int64) (any, error) {
	selected, err := readPrivate[int64](r, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if (id != JoyLifeCivilizationActivityID && id != JoyLifeCivilizationAgainActivityID) || selected != id || Get(r, 16180) != id || count < 1 || count > 1000 {
		return nil, Deny("invalid civilization energy context")
	}
	p, err := e.joyCivilState(r, id, false)
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilSettle(p); err != nil {
		return nil, err
	}
	v, err := e.joyCivilEnergy(r, p)
	if err != nil {
		return nil, err
	}
	// Missing server customConfig XIUXIAN_ENERGY_OBTAIN2: local value 1.
	speed := e.joyCivilRow("JoylifeState", p.Kind, p.StateID).N("practiceSpeed")
	if speed <= 0 || speed > 9007199254740991/count || p.Practice > 9007199254740991-count*speed || v.Luck > 9007199254740991-count || v.Used > 9007199254740991-count {
		return nil, Deny("civilization energy overflow")
	}
	itemID := joyCivilEnergyItem
	if id == 817 {
		itemID = 177109
	}
	if err = Spend(r, itemID, count); err != nil {
		return nil, err
	}
	p.Practice += count * speed
	v.Luck += count
	v.Used += count
	if err = writePrivate(r, joyCivilKey(id), p); err != nil {
		return nil, err
	}
	if err = writePrivate(r, joyCivilEnergyKey(id), v); err != nil {
		return nil, err
	}
	return map[string]any{"lastEnergyRecTime": v.Anchor * 1000, "practiceVal": p.Practice, "luckPoint": v.Luck}, nil
}
