package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) fiveHillRecoverEnergy(r *storage.Role, p *FiveHillJourney) error {
	const id int64 = 137012
	row := e.Config.Get("Item", id)
	params := row.A("effect_param")
	if row.N("effect") != 11 || len(params) != 4 {
		return Deny("five hill recovery configuration unavailable")
	}
	interval, cap, step := gameconfig.Number(params[0]), gameconfig.Number(params[1]), gameconfig.Number(params[3])
	now, count := e.Sec(), Get(r, Key(13005, id))
	if interval <= 0 || cap <= 0 || step <= 0 || count < 0 || count > 9007199254740991 || now <= 0 {
		return Deny("invalid five hill recovery state")
	}
	if p.EnergyAt <= 0 || count >= cap {
		p.EnergyAt = now
	} else if now >= p.EnergyAt {
		cycles := (now - p.EnergyAt) / interval
		if cycles > 0 {
			amount := cap - count
			if cycles <= amount/step {
				amount = cycles * step
			}
			r.Set(Key(13005, id), count+amount)
			p.EnergyAt += cycles * interval
		}
	}
	r.Set(Key(4005, id), p.EnergyAt)
	return nil
}

// The native item endpoint projects the journey's clock, never a second clock.
// Before entry it may acknowledge time but cannot grant initial activity energy.
func (e *Engine) FiveHillLocalRecoverItem(r *storage.Role) error {
	if Get(r, Key(2004, 5037)) == 0 {
		return Deny("five hill locked")
	}
	p, err := readPrivate[FiveHillJourney](r, fiveHillLocalKey)
	if err != nil {
		return err
	}
	begin, end, _ := e.activityPeriod()
	if p.Begin != begin || p.Version != fiveHillLocalVersion || e.Sec() >= end {
		r.Set(Key(4005, 137012), e.Sec())
		return nil
	}
	if err = e.fiveHillRecoverEnergy(r, &p); err != nil {
		return err
	}
	return writePrivate(r, fiveHillLocalKey, p)
}
