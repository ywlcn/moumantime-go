package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Called only by a successful FinishSchoolTasks transaction, before starting the
// next task. The original UI forces a harvest popup on configured tasks7/21.
// The unavailable original server's officer list interpretation is a local rule:
// each configured value is one actual officer ID, including repeated entries.
func (e *Engine) SchoolTaskHarvest(r *storage.Role, task int64) error {
	special := false
	for _, raw := range e.Config.Constants.A("SCHOOL_SPEC_SETTLE_TASK") {
		if gameconfig.Number(raw) == task {
			special = true
		}
	}
	if !special {
		return nil
	}
	p, props, err := e.schoolSource(r)
	if err != nil {
		return err
	}
	if p.Specials[task] {
		return nil
	}
	school := int64(0)
	for _, row := range e.Config.Tables["School"] {
		id := row.N("tid")
		if id != 701 && Get(r, Key(1112, id)) > 0 {
			school = id
			break
		}
	}
	if school == 0 {
		return Deny("tutorial harvest requires a built school")
	}
	ids := e.Config.Constants.A("SCHOOL_SPEC_SETTLE_OFFICER")
	if len(ids) == 0 {
		return Deny("tutorial officer configuration missing")
	}
	money := e.Config.Constants.N("SCHOOL_SPEC_SETTLE_MONEY")
	if money < 0 || p.Money > 9007199254740991-money {
		return Deny("tutorial harvest money overflow")
	}
	for _, raw := range ids {
		id := gameconfig.Number(raw)
		if e.Config.Get("SchoolOfficer", id) == nil {
			return Deny("unknown tutorial officer")
		}
		if err = schoolSafeAdd(p.Officers, id, 1); err != nil {
			return err
		}
	}
	n := int64(len(ids))
	if err = schoolSafeAdd(p.Schools, school, n); err != nil {
		return err
	}
	for _, key := range []int64{25112, Key(51112, school)} {
		if Get(r, key) > 9007199254740991-n {
			return Deny("tutorial student counter overflow")
		}
		r.Set(key, Get(r, key)+n)
	}
	p.Money += money
	p.Specials[task] = true
	return e.schoolProjectProduction(r, p, props)
}
