package gameplay

import (
	"math"
	"shiguang/pkg/storage"
)

func (e *Engine) EgyptSoldierTypeForBuild(build int64) int64 {
	for _, row := range e.Config.Tables["EgyptSoldierType"] {
		if row.N("build") == build {
			return row.N("tid")
		}
	}
	return 0
}

func (e *Engine) UnlockEgyptSoldier(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("EgyptSoldier", id)
	if row == nil {
		return Deny("unknown Egypt soldier")
	}
	kind := row.N("type")
	current := Get(r, Key(24113, kind))
	if current >= id {
		return nil
	}
	var next int64
	for _, unit := range e.Config.Tables["EgyptSoldier"] {
		if unit.N("type") == kind && unit.N("tid") > current && (next == 0 || unit.N("tid") < next) {
			next = unit.N("tid")
		}
	}
	if next != id {
		return Deny("Egypt soldier tier prerequisite incomplete")
	}
	if err := e.Require(r, row["unlock_cons"], 0); err != nil {
		return err
	}
	r.Set(Key(24113, kind), id)
	return e.EgyptSync(r)
}

func (e *Engine) EgyptSoldierProps(r *storage.Role, kind int64) (map[int64]float64, error) {
	unit := e.Config.Get("EgyptSoldier", Get(r, Key(24113, kind)))
	values := map[int64]float64{}
	if unit == nil {
		return values, nil
	}
	values[402] = float64(unit.N("dmg"))
	values[405] = float64(unit.N("hp"))
	err := e.EgyptEffects(r, func(effect, arg, value int64) error {
		ef := e.Config.Get("Effect", effect)
		prop := e.Config.Get("Prop", ef.N("prop"))
		if prop.N("owner") != 12 {
			return nil
		}
		match := false
		switch ef.N("code_range") {
		case 12:
			match = arg == kind
		case 153:
			match = true
		default:
			return Deny("unsupported Egypt soldier effect range")
		}
		if match {
			values[prop.N("tid")] += float64(value)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	values[404] = values[402] * (1 + values[403]/1000)
	values[407] = values[405] * (1 + values[406]/1000)
	values[2301] += math.Ceil(values[408] * values[404] * values[407] / float64(max(1, e.Config.Constants.N("SINGLE_SOLDIER_POWER_RATE"))))
	for _, n := range values {
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 9e14 {
			return nil, Deny("Egypt soldier property overflow")
		}
	}
	return values, nil
}
