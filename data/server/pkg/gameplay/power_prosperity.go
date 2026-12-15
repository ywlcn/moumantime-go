package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// ProsperityBreakdown follows Prop2112/2123/2124. Combat power (Prop2110)
// and production-worth power are separate client properties, not prosperity.
type ProsperityBreakdown struct {
	Parts   map[string]int64 `json:"parts"`
	Base    int64            `json:"base"`
	Percent int64            `json:"percent"`
	Total   int64            `json:"total"`
}

func (e *Engine) prosperity(r *storage.Role, companion, research, school int64) (ProsperityBreakdown, error) {
	// Egypt's 3113 and SchoolOfficer mission combat power do not link to 2123.
	companion -= Get(r, 3113)
	if Get(r, Key(2004, 3101)) > 0 {
		for _, row := range e.Config.Tables["SchoolOfficer"] {
			school -= Get(r, Key(27112, row.N("tid"))) * row.N("power")
		}
	}
	p := ProsperityBreakdown{Parts: map[string]int64{"companions": companion, "research": research, "school": school}}
	const limit = int64(9007199254740991)
	add := func(part string, v int64) error {
		if v < 0 || v > limit-p.Parts[part] {
			return Deny("prosperity component overflow")
		}
		p.Parts[part] += v
		return nil
	}
	curve := func(part string, id, lv int64) error {
		if id == 0 {
			return nil
		}
		v, err := e.CurveValue(id, lv)
		if err != nil {
			return err
		}
		return add(part, v)
	}
	leader := e.Config.Get("Leader", Get(r, 5001))
	age := e.Config.Get("LeaderAge", leader.N("leader_age"))
	if err := add("leader", leader.N("power")); err != nil {
		return p, err
	}
	if err := add("leader", age.N("power")); err != nil {
		return p, err
	}
	p.Percent = age.N("power_percent")
	for _, b := range e.Config.Tables["Build"] {
		id := b.N("tid")
		if Get(r, Key(3020, id)) == 0 {
			continue
		}
		if err := add("building", e.BuildLevel(id, Get(r, Key(2020, id))).N("lv_power")); err != nil {
			return p, err
		}
		n, v := Get(r, Key(4020, id)), b.N("worker_power")
		if n < 0 || v < 0 || n > limit/max(1, v) {
			return p, Deny("worker prosperity overflow")
		}
		if err := add("building", n*v); err != nil {
			return p, err
		}
	}
	for _, entry := range []struct {
		table string
		attr  int64
		field string
	}{{"Facility", 29020, "power"}, {"Tool", 30020, "power"}, {"Tech", 1012, "add_power"}} {
		for _, row := range e.Config.Tables[entry.table] {
			if Get(r, Key(entry.attr, row.N("tid"))) > 0 {
				part := "building"
				if entry.table == "Tech" {
					part = "technology"
				}
				if err := add(part, row.N(entry.field)); err != nil {
					return p, err
				}
			}
		}
	}
	for _, row := range e.Config.Tables["SoldierType"] {
		id := row.N("tid")
		n := Get(r, Key(1021, id))
		v := e.Config.Get("Soldier", Get(r, Key(2021, id))).N("power")
		if n < 0 || v < 0 || n > limit/max(1, v) {
			return p, Deny("soldier prosperity overflow")
		}
		if err := add("soldiers", n*v); err != nil {
			return p, err
		}
	}
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		ef := e.giantEffect(r, id)
		if err := add("giants", ef.N("add_power")); err != nil {
			return p, err
		}
		if err := curve("giants", ef.N("level_power"), Get(r, Key(2022, id))); err != nil {
			return p, err
		}
		star := Get(r, Key(8022, id))
		if e.Config.Get("GiantStar", star) != nil {
			if err := curve("giants", ef.N("star_power"), star); err != nil {
				return p, err
			}
		}
	}
	for _, entry := range []struct {
		table string
		attr  int64
	}{{"GiantSkin", 18022}, {"GiantEquip", 21022}} {
		for _, row := range e.Config.Tables[entry.table] {
			if lv := Get(r, Key(entry.attr, row.N("tid"))); lv > 0 {
				if err := curve("giants", row.N("power_config"), lv); err != nil {
					return p, err
				}
			}
		}
	}
	for _, row := range e.Config.Tables["GiantNode"] {
		if Get(r, Key(29022, row.N("tid"))) > 0 {
			if err := add("giants", row.N("power")); err != nil {
				return p, err
			}
		}
	}
	for _, row := range e.Config.Tables["GiantGodhood"] {
		id := row.N("tid")
		stage := e.Config.Get("GiantGodhoodStage", Get(r, Key(47022, id)))
		if Get(r, Key(2004, 6420)) == 0 || Get(r, Key(1022, id)) == 0 || stage == nil {
			continue
		}
		for _, v := range []int64{e.Config.Get("GiantGodhoodLv", Get(r, Key(46022, id))).N("power"), stage.N("power"), e.Config.Get("GiantGodhoodEngraving", Get(r, Key(50022, id))).N("power")} {
			if err := add("giants", v); err != nil {
				return p, err
			}
		}
	}
	for _, row := range e.Config.Tables["GiantCombinationSkillLv"] {
		if lv := Get(r, Key(1167, row.N("skill_id"))); lv > 0 && lv == row.N("skill_lv") {
			if err := add("giants", row.N("add_power")); err != nil {
				return p, err
			}
		}
	}
	for _, row := range e.Config.Tables["ItemPower"] {
		n, v := Get(r, Key(8005, row.N("tid"))), row.N("add_power")
		if n < 0 || v < 0 || n > limit/max(1, v) {
			return p, Deny("item prosperity overflow")
		}
		if err := add("items", n*v); err != nil {
			return p, err
		}
	}
	for _, row := range e.Config.Tables["Wonder"] {
		id := row.N("tid")
		if Get(r, Key(16095, id)) > 0 {
			if err := add("wonders", row.N("add_power")); err != nil {
				return p, err
			}
		}
	}
	for _, row := range e.Config.Tables["HouseItem"] {
		if lv := Get(r, Key(1300, row.N("tid"))); lv > 0 {
			if err := add("house", e.houseItemLevel(row.N("tid"), lv).N("power")); err != nil {
				return p, err
			}
		}
	}
	for _, row := range e.Config.Tables["HouseSuit"] {
		if lv := Get(r, Key(3300, row.N("tid"))); lv > 0 && lv <= int64(len(row.A("power"))) {
			if err := add("house", gameconfig.Number(row.A("power")[lv-1])); err != nil {
				return p, err
			}
		}
	}
	if lv := Get(r, 4300); lv > 0 {
		if err := add("house", e.Config.Get("HouseLv", lv).N("power")); err != nil {
			return p, err
		}
	}
	for _, v := range p.Parts {
		if v < 0 || v > limit-p.Base {
			return p, Deny("prosperity sum overflow")
		}
		p.Base += v
	}
	total := math.Ceil(float64(p.Base) * (1000 + float64(p.Percent)) / 1000)
	if p.Percent < 0 || math.IsNaN(total) || math.IsInf(total, 0) || total < 0 || total > float64(limit) {
		return p, Deny("prosperity exceeds limit")
	}
	p.Total = int64(total)
	return p, nil
}

func (e *Engine) Prosperity(r *storage.Role) (ProsperityBreakdown, error) {
	companions, err := e.companionPower(r)
	if err != nil {
		return ProsperityBreakdown{}, err
	}
	research, err := e.researchPower(r)
	if err != nil {
		return ProsperityBreakdown{}, err
	}
	school, err := e.schoolPower(r)
	if err != nil {
		return ProsperityBreakdown{}, err
	}
	return e.prosperity(r, companions, research, school)
}
