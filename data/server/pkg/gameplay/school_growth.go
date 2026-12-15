package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) schoolStep(id, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["SchoolStep"] {
		if row.N("school") == id && row.N("step_lv") == lv {
			return row
		}
	}
	return nil
}
func (e *Engine) schoolChildren(id int64) []gameconfig.Row {
	out := []gameconfig.Row{}
	for _, row := range e.Config.Tables["SchoolChild"] {
		if row.N("school") == id {
			out = append(out, row)
		}
	}
	return out
}
func (e *Engine) schoolChildMax(r *storage.Role, id int64) (int64, error) {
	child := e.Config.Get("SchoolChild", id)
	if child == nil {
		return 0, Deny("unknown school child building")
	}
	row := e.schoolStep(child.N("school"), Get(r, Key(2112, child.N("school"))))
	if row == nil {
		return 0, Deny("school building has invalid step")
	}
	for i, c := range e.schoolChildren(child.N("school")) {
		if c.N("tid") == id {
			if i >= len(row.A("lv_max_list")) {
				return 0, Deny("school child maximum unavailable")
			}
			return gameconfig.Number(row.A("lv_max_list")[i]), nil
		}
	}
	return 0, Deny("school child maximum unavailable")
}
func (e *Engine) SchoolGrowthSync(r *storage.Role) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil
	}
	if Get(r, 36112) == 0 {
		start := Get(r, Key(4004, 3101))
		if start <= 0 {
			start = e.Sec()
		}
		r.Set(36112, (start+28800)/86400+1)
	}
	for _, school := range e.Config.Tables["School"] {
		id := school.N("tid")
		if Get(r, Key(1112, id)) == 0 {
			continue
		}
		lv := Get(r, Key(2112, id))
		if lv == 0 {
			lv = 1
			r.Set(Key(2112, id), lv)
		}
		if e.schoolStep(id, lv) == nil {
			return Deny("invalid persisted school step")
		}
		for _, child := range e.schoolChildren(id) {
			if child.N("unlock_step") <= lv && Get(r, Key(3112, child.N("tid"))) == 0 {
				r.Set(Key(3112, child.N("tid")), int64(1))
			}
		}
	}
	return nil
}
func (e *Engine) schoolBuildingAvailable(r *storage.Role, id int64) error {
	if e.Config.Get("School", id) == nil || Get(r, Key(2004, 3101)) == 0 || Get(r, Key(1112, id)) == 0 {
		return Deny("school building unavailable")
	}
	return nil
}
func (e *Engine) SchoolUnlock(r *storage.Role, id int64) error {
	row := e.Config.Get("School", id)
	if row == nil || Get(r, Key(2004, 3101)) == 0 {
		return Deny("school unavailable")
	}
	if Get(r, Key(1112, id)) != 0 {
		return nil
	}
	if err := e.Require(r, row["con_value"], 0); err != nil {
		return err
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return err
	}
	r.Set(Key(1112, id), true)
	r.Set(Key(2112, id), int64(1))
	return e.SchoolGrowthSync(r)
}
func (e *Engine) SchoolChildUpgrade(r *storage.Role, id int64, all bool) error {
	return e.schoolChildUpgrade(r, id, all, true)
}
func (e *Engine) schoolChildUpgrade(r *storage.Role, id int64, all, requirePrivilege bool) error {
	school := id
	if !all {
		school = e.Config.Get("SchoolChild", id).N("school")
	}
	if err := e.schoolBuildingAvailable(r, school); err != nil {
		return err
	}
	if all && requirePrivilege && Get(r, Key(2096, 3)) == 0 && Get(r, Key(1096, 3)) <= e.Sec() && Get(r, 29063) == 0 {
		return Deny("school one-key upgrade privilege inactive")
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return err
	}
	upgraded := false
	for attempts := 0; attempts < 10000; attempts++ {
		var chosen gameconfig.Row
		cost := int64(9007199254740991)
		for _, child := range e.schoolChildren(school) {
			cid := child.N("tid")
			if !all && cid != id || child.N("unlock_step") > Get(r, Key(2112, school)) {
				continue
			}
			lv := Get(r, Key(3112, cid))
			cfg := e.Config.Get("SchoolChildLv", child.N("lv_cfg"))
			maximum, er := e.schoolChildMax(r, cid)
			if er != nil {
				return er
			}
			if lv < 1 || cfg == nil || lv > int64(len(cfg.A("lv"))) {
				return Deny("invalid persisted school child level")
			}
			if lv >= maximum || lv >= int64(len(cfg.A("lv"))) {
				continue
			}
			if lv > int64(len(cfg.A("cost_count"))) {
				return Deny("school child cost unavailable")
			}
			n := gameconfig.Number(cfg.A("cost_count")[lv-1])
			if n <= 0 {
				return Deny("invalid school child cost")
			}
			if Get(r, Key(13005, child.N("cost"))) >= n && n < cost {
				chosen = child
				cost = n
			}
		}
		if chosen == nil {
			break
		}
		if err := Spend(r, chosen.N("cost"), cost); err != nil {
			return err
		}
		key := Key(3112, chosen.N("tid"))
		r.Set(key, Get(r, key)+1)
		upgraded = true
		if !all {
			break
		}
	}
	if !upgraded {
		return Deny("school child maxed, locked or funds insufficient")
	}
	return nil
}
func (e *Engine) SchoolStepUp(r *storage.Role, id int64) error {
	if err := e.schoolBuildingAvailable(r, id); err != nil {
		return err
	}
	lv := Get(r, Key(2112, id))
	row := e.schoolStep(id, lv)
	if row == nil || e.schoolStep(id, lv+1) == nil {
		return Deny("school building at maximum step")
	}
	for _, con := range row.A("step_cons") {
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	costs := e.Config.Constants.A("SCHOOL_STEP_COST_ITEM")
	if len(costs) != len(row.A("cost_counts")) {
		return Deny("invalid school step cost")
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return err
	}
	for i, raw := range costs {
		n := gameconfig.Number(row.A("cost_counts")[i])
		if n <= 0 {
			return Deny("invalid school step fee")
		}
		if err := Spend(r, gameconfig.Number(raw), n); err != nil {
			return err
		}
	}
	r.Set(Key(2112, id), lv+1)
	return e.SchoolGrowthSync(r)
}
func (e *Engine) SchoolStarUp(r *storage.Role) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return Deny("school locked")
	}
	lv := Get(r, 6112)
	row := e.Config.Get("SchoolStar", lv)
	if row == nil || e.Config.Get("SchoolStar", lv+1) == nil {
		return Deny("school star at maximum")
	}
	for _, con := range row.A("unlock_cons") {
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return err
	}
	r.Set(6112, lv+1)
	return nil
}
func (e *Engine) SchoolAppoint(r *storage.Role, giant, school int64) error {
	if Get(r, Key(2004, 3101)) == 0 || e.Config.Get("Giant", giant) == nil || Get(r, Key(1022, giant)) == 0 {
		return Deny("school teacher not owned")
	}
	if Get(r, Key(5112, giant)) == school {
		return nil
	}
	if school != 0 {
		if err := e.schoolBuildingAvailable(r, school); err != nil {
			return err
		}
		cfg := e.Config.Get("School", school)
		g := e.Config.Get("Giant", giant)
		match := false
		for _, raw := range g.A("school_trends") {
			if inventContains(cfg.A("school_trends"), gameconfig.Number(raw)) {
				match = true
			}
		}
		if !match && !inventContains(cfg.A("giants"), giant) {
			return Deny("school teacher has no matching philosophy")
		}
		var capacity, used int64
		for _, seat := range e.Config.Tables["SchoolSeat"] {
			if seat.N("school") == school && Get(r, Key(4112, seat.N("tid"))) != 0 {
				capacity++
			}
		}
		for _, g := range e.Config.Tables["Giant"] {
			if Get(r, Key(5112, g.N("tid"))) == school {
				used++
			}
		}
		if used >= capacity {
			return Deny("school appointment seats full")
		}
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return err
	}
	r.Set(Key(5112, giant), school)
	return nil
}
