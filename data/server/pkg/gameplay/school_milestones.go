package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func schoolTrialActive(r *storage.Role, at int64) bool {
	return Get(r, Key(2096, 3)) > 0 || Get(r, Key(1096, 3)) > at
}

func (e *Engine) SchoolActiveLimit(r *storage.Role) error {
	if Get(r, Key(2004, 3101)) == 0 || Get(r, 42112) != 0 {
		return Deny("school trial unavailable")
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return err
	}
	r.Set(42112, true)
	r.Set(Key(1096, 3), max(e.Sec(), Get(r, Key(1096, 3)))+e.Config.Constants.N("SCHOOL_RECHARGE_TIME"))
	return nil
}

func (e *Engine) SchoolMissionPower(r *storage.Role, ids []int64, mission int64) (int64, error) {
	row := e.Config.Get("SchoolMission", mission)
	if row == nil || len(ids) > int(e.Config.Constants.N("SCHOOL_MISSION_APPOINT_COUNT")) {
		return 0, Deny("invalid school mission team")
	}
	var base, rate int64
	for _, officer := range e.Config.Tables["SchoolOfficer"] {
		n, v := Get(r, Key(27112, officer.N("tid"))), officer.N("power")
		if n < 0 || v < 0 || (n > 0 && v > 9007199254740991/n) || base > 9007199254740991-n*v {
			return 0, Deny("school officer power overflow")
		}
		base += n * v
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		giant := e.Config.Get("Giant", id)
		if giant == nil || seen[id] || Get(r, Key(1022, id)) == 0 {
			return 0, Deny("school mission giant unavailable")
		}
		seen[id] = true
		step := e.Config.Get("SchoolTrendStep", Get(r, Key(9112, id)))
		trend := e.Config.Get("SchoolMissionTrend", step.N("quality"))
		if step == nil || trend == nil {
			return 0, Deny("school mission giant quality unavailable")
		}
		for _, raw := range giant.A("school_trends") {
			if inventContains(row.A("trends"), gameconfig.Number(raw)) {
				rate += trend.N("rate")
			}
		}
	}
	mult := 1000 + rate
	if mult < 1000 || mult > 1000000 || base/1000 > 9007199254740991/mult {
		return 0, Deny("school mission power overflow")
	}
	power := base/1000*mult + (base%1000*mult+999)/1000
	if power > 9007199254740991 {
		return 0, Deny("school mission power overflow")
	}
	return power, nil
}

func (e *Engine) SchoolMissionFight(r *storage.Role, ids []int64) (*Award, error) {
	return e.schoolMissionFight(r, ids, true)
}
func (e *Engine) schoolMissionFight(r *storage.Role, ids []int64, enforceRate bool) (*Award, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil, Deny("school unavailable")
	}
	if enforceRate && state(r)["school:mission-last-sec"] >= e.Sec() {
		return nil, Deny("school debate result already submitted this second")
	}
	last := Get(r, 34112)
	next := int64(0)
	if last == 0 {
		if rows := e.Config.Tables["SchoolMission"]; len(rows) > 0 {
			next = rows[0].N("tid")
		}
	} else {
		rows := e.Config.Tables["SchoolMission"]
		for i, row := range rows {
			if row.N("tid") == last && i+1 < len(rows) {
				next = rows[i+1].N("tid")
				break
			}
		}
	}
	row := e.Config.Get("SchoolMission", next)
	if row == nil {
		return nil, Deny("school debates complete or invalid progress")
	}
	power, err := e.SchoolMissionPower(r, ids, next)
	if err != nil {
		return nil, err
	}
	if power < row.N("power") {
		return nil, Deny("school debate power insufficient")
	}
	a := NewAward()
	if err = e.grantLists(r, a, row.A("award_item"), row.A("award_count")); err != nil {
		return nil, err
	}
	r.Set(34112, next)
	state(r)["school:mission-last-sec"] = e.Sec()
	return a, nil
}

type SchoolAchieveChange struct {
	Tid     int64 `json:"tid" msgpack:"tid"`
	FromIdx int64 `json:"fromIdx" msgpack:"fromIdx"`
	EndIdx  int64 `json:"endIdx" msgpack:"endIdx"`
}

func (e *Engine) schoolAchieveRows(quality int64) []gameconfig.Row {
	out := []gameconfig.Row{}
	for _, row := range e.Config.Tables["SchoolAchieve"] {
		if row.N("quality") == quality {
			out = append(out, row)
		}
	}
	return out
}
func (e *Engine) SchoolGainAchieve(r *storage.Role, id int64, all bool) ([]SchoolAchieveChange, error) {
	if Get(r, Key(2004, 3101)) == 0 {
		return nil, Deny("school unavailable")
	}
	if !all && e.Config.Get("SchoolOfficer", id) == nil {
		return nil, Deny("unknown school officer")
	}
	if err := e.schoolBeforeGrowth(r); err != nil {
		return nil, err
	}
	result := []SchoolAchieveChange{}
	for _, officer := range e.Config.Tables["SchoolOfficer"] {
		tid := officer.N("tid")
		if !all && tid != id {
			continue
		}
		rows := e.schoolAchieveRows(officer.N("quality"))
		old := Get(r, Key(7112, tid))
		lv := old
		if lv < 0 || lv > int64(len(rows)) {
			return nil, Deny("invalid school officer achievement level")
		}
		for lv < int64(len(rows)) && Get(r, Key(27112, tid)) >= rows[lv].N("need_count") {
			lv++
			if !all {
				break
			}
		}
		if lv > old {
			r.Set(Key(7112, tid), lv)
			result = append(result, SchoolAchieveChange{tid, old, lv})
		}
	}
	if len(result) == 0 {
		return nil, Deny("no school officer achievement available")
	}
	return result, nil
}

func (e *Engine) SchoolMilestoneEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if schoolTrialActive(r, e.Sec()) {
		if err := apply(3107, 0, e.Config.Constants.N("SCHOOL_RECHARGE_SUMMON")); err != nil {
			return err
		}
		for _, school := range e.Config.Tables["School"] {
			if school.N("tid") != 701 {
				if err := apply(3108, school.N("tid"), e.Config.Constants.N("SCHOOL_RECHARGE_STUDY")); err != nil {
					return err
				}
			}
		}
	}
	for _, officer := range e.Config.Tables["SchoolOfficer"] {
		lv := Get(r, Key(7112, officer.N("tid")))
		if lv == 0 {
			continue
		}
		rows := e.schoolAchieveRows(officer.N("quality"))
		if lv < 0 || lv > int64(len(rows)) {
			return Deny("invalid school achievement effect level")
		}
		values := rows[lv-1].A("prop_values")
		params := officer.A("effects_param")
		for i, raw := range officer.A("effects") {
			if i >= len(values) || i >= len(params) {
				return Deny("school achievement effect shape mismatch")
			}
			if err := apply(gameconfig.Number(raw), gameconfig.Number(params[i]), gameconfig.Number(values[i])); err != nil {
				return err
			}
		}
	}
	return nil
}
