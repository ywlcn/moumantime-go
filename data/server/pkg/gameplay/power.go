package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Mirrors the client's powerUtil arithmetic for the implemented base progression.
// History is authoritative and monotonic; client display values cannot raise it.
func (e *Engine) PowerDerived(r *storage.Role) error {
	if derivedFresh(r) {
		return nil
	}
	if err := e.FireArmourDerived(r); err != nil {
		return err
	}
	var giantPower, buildPower, techPower, armPower, worth int64
	byType := map[int64]int64{}
	for _, row := range e.Config.Tables["Giant"] {
		id := row.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		ef := e.giantEffect(r, id)
		soldiers, err := e.CurveValue(ef.N("soldier_add"), max(1, Get(r, Key(2022, id))))
		if err != nil {
			return err
		}
		workers, err := e.CurveValue(ef.N("worker_add"), max(1, Get(r, Key(2022, id))))
		if err != nil {
			return err
		}
		workerBonus, err := e.schoolCapacity(r, id, 2)
		if err != nil {
			return err
		}
		workers += workerBonus
		soldierBonus, err := e.schoolCapacity(r, id, 3)
		if err != nil {
			return err
		}
		soldiers += soldierBonus
		var wonderLeadership int64
		if err := e.wonderEffects(r, func(effect, arg, value int64) error {
			if e.Config.Get("Effect", effect).N("prop") == 107 {
				wonderLeadership += value
			}
			return nil
		}); err != nil {
			return err
		}
		if wonderLeadership != 0 {
			value := math.Ceil(float64(soldiers) * (1 + float64(wonderLeadership)/1000))
			if value < 0 || value > 9e14 {
				return Deny("wonder leadership exceeds limit")
			}
			soldiers = int64(value)
		}
		level := max(1, e.Config.Get("GiantStar", Get(r, Key(8022, id))).N("fight_skill_lv"))
		p := float64(Get(r, Key(4099, id)))*float64(e.Config.Constants.N("GIANT_DMG_POWER_RATE"))/1000 + float64(Get(r, Key(5099, id)))*float64(e.Config.Constants.N("GIANT_HP_POWER_RATE"))/1000
		p = math.Ceil(p) + math.Ceil(float64(soldiers)*float64(e.Config.Constants.N("GIANT_SOLDIER_COUNT_POWER_RATE"))/1000) + math.Ceil(float64(workers)*float64(e.Config.Constants.N("GIANT_WORKER_COUNT_POWER_RATE"))/1000) + math.Ceil(float64(level)*float64(e.Config.Constants.N("GIANT_SKILL_LV_POWER_RATE"))/1000)
		for i, raw := range e.Config.Constants.A("GIANT_FIRE_ARMOUR_PARAMS") {
			if i > 1 {
				break
			}
			p += float64(Get(r, Key(86099+int64(i)*1000, id))) * float64(gameconfig.Number(raw))
		}
		if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 9e14 {
			return Deny("giant power exceeds limit")
		}
		v := int64(math.Ceil(p))
		r.Set(Key(52099, id), v)
		r.Set(Key(7099, id), soldiers)
		giantPower += v
		byType[row.N("soldier_type")] += v
	}
	for _, row := range e.Config.Tables["SoldierType"] {
		r.Set(Key(55099, row.N("tid")), byType[row.N("tid")])
	}
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if Get(r, Key(3020, id)) == 0 {
			continue
		}
		buildPower += e.BuildLevel(id, Get(r, Key(2020, id))).N("lv_power")
		if b.N("type") == 2 {
			p, err := e.productionProps(r, id)
			if err != nil {
				return err
			}
			worth += int64(math.Floor(p[213] * float64(e.Config.Get("ProdShow", b.N("res_tid")).N("prod_worth")) / 1000))
		}
		if b.N("type") == 4 {
			kind := b.N("arm")
			s := e.Config.Get("Soldier", Get(r, Key(2021, kind)))
			v := math.Ceil(float64(Get(r, Key(1021, kind))) * float64(s.N("dmg")) * float64(s.N("hp")) / float64(max(1, e.Config.Constants.N("SINGLE_SOLDIER_POWER_RATE"))))
			if v > 9e14 {
				return Deny("army power exceeds limit")
			}
			armPower += int64(v)
		}
	}
	for _, t := range e.Config.Tables["Tech"] {
		if Get(r, Key(1012, t.N("tid"))) > 0 {
			techPower += t.N("add_power")
		}
	}
	for _, f := range e.Config.Tables["Facility"] {
		if Get(r, Key(29020, f.N("tid"))) > 0 {
			buildPower += f.N("power")
		}
	}
	for _, tool := range e.Config.Tables["Tool"] {
		if Get(r, Key(30020, tool.N("tid"))) != 0 {
			buildPower += tool.N("power")
		}
	}
	var curve gameconfig.Row
	for _, v := range e.Config.Tables["ProdWorthPower"] {
		if v.N("need_value") <= worth && (curve == nil || v.N("need_value") > curve.N("need_value")) {
			curve = v
		}
	}
	wp := float64(0)
	if curve != nil && worth > 0 {
		wp = math.Pow(float64(worth), float64(curve.N("calc_value_n3"))/float64(curve.N("calc_value_n4"))) * float64(curve.N("calc_value_n1")) / float64(curve.N("calc_value_n2"))
	}
	if math.IsNaN(wp) || math.IsInf(wp, 0) || wp > 9e14 {
		return Deny("production power exceeds limit")
	}
	companion, err := e.companionPower(r)
	if err != nil {
		return err
	}
	var extraAttack, extraHP int64
	if err := e.companionEffects(r, func(effect, arg, v int64) error {
		switch e.Config.Get("Effect", effect).N("prop") {
		case 108:
			extraAttack += v
		case 109:
			extraHP += v
		}
		return nil
	}); err != nil {
		return err
	}
	r.Set(1099, extraAttack)
	r.Set(2099, extraHP)
	team := int64(math.Ceil(float64(extraAttack)*float64(e.Config.Constants.N("GIANT_DMG_POWER_RATE"))/1000 + float64(extraHP)*float64(e.Config.Constants.N("GIANT_HP_POWER_RATE"))/1000))
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") == 0 {
			team += Get(r, Key(52099, Get(r, Key(1024, slot.N("tid")))))
		}
	}
	r.Set(49099, team)
	research, err := e.researchPower(r)
	if err != nil {
		return err
	}
	school, err := e.schoolPower(r)
	if err != nil {
		return err
	}
	r.Set(35112, school)
	prosperity, err := e.prosperity(r, companion, research, school)
	if err != nil {
		return err
	}
	total := prosperity.Total
	for key, value := range map[int64]int64{56099: worth, 57099: int64(math.Ceil(wp)), 58099: buildPower, 59099: techPower, 60099: armPower, 61099: giantPower, 62099: total} {
		r.Set(key, value)
	}
	r.Set(24001, max(Get(r, 24001), total))
	return nil
}
