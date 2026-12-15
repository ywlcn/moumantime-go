package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) PeopleAddDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if state(r)["people:add:day"] != day {
		state(r)["people:add:day"] = day
		r.Set(13002, 0)
	}
}

func (e *Engine) PeopleAddRemaining(r *storage.Role) int64 {
	return max(0, Get(r, 14002)-max(0, e.Sec()-Get(r, 15002)))
}

func (e *Engine) UsePeopleAdd(r *storage.Role) error {
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	e.PeopleAddDaily(r)
	costs := e.Config.Constants.A("PEOPLE_ADD_COST_LIST")
	n := Get(r, 13002)
	if n < 0 || n >= int64(len(costs)) {
		return Deny("daily migration encouragement limit")
	}
	if err := Spend(r, e.Config.Constants.N("PEOPLE_ADD_COST_ITEM"), gameconfig.Number(costs[n])); err != nil {
		return err
	}
	r.Set(14002, e.PeopleAddRemaining(r)+e.Config.Constants.N("PEOPLE_ADD_DURATION"))
	r.Set(15002, e.Sec())
	r.Set(13002, n+1)
	return nil
}

func (e *Engine) UnlockPeople(r *storage.Role, tid int64) error {
	// PeopleChartInfo sends the person ID, not the PeopleAge row ID.
	if e.Config.Get("PeopleChart", tid) == nil {
		return Deny("unknown people")
	}
	current := Get(r, Key(1019, tid))
	age := e.Config.Get("Age", current).N("next")
	if age <= 0 || age > Get(r, 1007) {
		return Deny("people age locked")
	}
	var row gameconfig.Row
	for _, candidate := range e.Config.Tables["PeopleAge"] {
		if candidate.N("people") == tid && candidate.N("age") == age {
			row = candidate
			break
		}
	}
	if row == nil {
		return Deny("people age configuration missing")
	}
	for _, con := range row.A("need_con") {
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(1019, tid), age)
	return nil
}
