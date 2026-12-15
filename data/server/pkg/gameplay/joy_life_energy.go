package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local activity binding: 155011 is the recovered JoyLife energy item. Its
// original Item effect defines 900-second recovery, capacity 30 and step 1.
// One consumed energy grants the current realm practiceSpeed and one luck point.
const joyLifeEnergyItem int64 = 155011

type JoyLifeEnergy struct{ Period, Anchor, Luck, Used int64 }

func (e *Engine) joyLifeEnergy(actor *storage.Role, p *JoyLifePractice) (*JoyLifeEnergy, error) {
	row := e.Config.Get("Item", joyLifeEnergyItem)
	if row == nil || row.N("effect") != 11 {
		return nil, Deny("joy life energy configuration missing")
	}
	params := row.A("effect_param")
	if len(params) != 4 {
		return nil, Deny("invalid joy life energy parameters")
	}
	interval, capacity, step := gameconfig.Number(params[0]), gameconfig.Number(params[1]), gameconfig.Number(params[3])
	if interval <= 0 || capacity <= 0 || step <= 0 {
		return nil, Deny("invalid joy life energy recovery")
	}
	v, err := readPrivate[*JoyLifeEnergy](actor, "joy-life:energy:v1")
	if err != nil {
		return nil, err
	}
	now := min(e.Sec(), p.Period+6*86400)
	count := Get(actor, Key(13005, joyLifeEnergyItem))
	if v == nil || v.Period != p.Period {
		v = &JoyLifeEnergy{Period: p.Period, Anchor: now}
		if count < capacity {
			if err = e.Grant(actor, NewAward(), joyLifeEnergyItem, capacity-count); err != nil {
				return nil, err
			}
		}
	} else if now > v.Anchor {
		if count >= capacity {
			v.Anchor = now
		} else {
			cycles := (now - v.Anchor) / interval
			if cycles > 0 {
				n := min(capacity-count, cycles*step)
				if err = e.Grant(actor, NewAward(), joyLifeEnergyItem, n); err != nil {
					return nil, err
				}
				v.Anchor += cycles * interval
			}
		}
	}
	actor.Set(Key(4005, joyLifeEnergyItem), v.Anchor)
	if err = writePrivate(actor, "joy-life:energy:v1", v); err != nil {
		return nil, err
	}
	return v, nil
}

func (e *Engine) JoyLifeEnergyUse(actor *storage.Role, activityID, count int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 || count < 1 || count > 1000 {
		return nil, Deny("invalid joy life energy use")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life energy outside active period")
	}
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, err
	}
	if err = e.joyLifeSettle(p); err != nil {
		return nil, err
	}
	v, err := e.joyLifeEnergy(actor, p)
	if err != nil {
		return nil, err
	}
	speed := e.joyLifeStateRow(p.StateID).N("practiceSpeed")
	if speed <= 0 || speed > 9007199254740991/count || p.Practice > 9007199254740991-count*speed || v.Luck > 9007199254740991-count || v.Used > 9007199254740991-count {
		return nil, Deny("joy life energy reward overflow")
	}
	if err = Spend(actor, joyLifeEnergyItem, count); err != nil {
		return nil, err
	}
	p.Practice += count * speed
	v.Luck += count
	v.Used += count
	if err = writePrivate(actor, joyLifeStateKey, p); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "joy-life:energy:v1", v); err != nil {
		return nil, err
	}
	return map[string]any{"lastEnergyRecTime": v.Anchor * 1000, "practiceVal": p.Practice, "luckPoint": v.Luck}, nil
}
