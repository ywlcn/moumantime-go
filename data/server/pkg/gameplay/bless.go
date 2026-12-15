package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) BlessSync(r *storage.Role) {
	if Get(r, Key(2004, 961)) == 0 {
		return
	}
	if e.Config.Get("Bless", Get(r, 7067)) == nil {
		r.Set(7067, 1)
	}
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["bless:day"]; !ok || old < day {
		state(r)["bless:day"] = day
		r.Set(4067, 0)
		r.Set(8067, 0)
		for key := range r.Attributes {
			// Today-role entries use the same numeric indexed attribute format.
			if id, err := strconv.ParseInt(key, 10, 64); err == nil && id >= 100000 && id%100000 == 2067 {
				r.Set(id, 0)
			}
		}
	}
	r.Set(16067, e.Config.Constants.N("BLESS_DAILY_BLESS_COUNT"))
	r.Set(17067, e.Config.Constants.N("BLESS_PER_ADD"))
}

func (e *Engine) blessCountAt(r *storage.Role, now int64) int64 {
	period := e.Config.Constants.N("BLESS_DISAPPEAR_TIME")
	if period <= 0 || Get(r, Key(2004, 961)) == 0 {
		return 0
	}
	return min(e.Config.Get("Bless", Get(r, 7067)).N("add_max"), max(0, (Get(r, 5067)-now+period-1)/period))
}

func (e *Engine) AdBless(r *storage.Role) error {
	if Get(r, Key(2004, 961)) == 0 {
		return Deny("blessing locked")
	}
	e.BlessSync(r)
	if Get(r, 4067) >= e.Config.Constants.N("BLESS_DAILY_AD_COUNT") {
		return Deny("daily blessing limit")
	}
	row := e.Config.Get("Bless", Get(r, 7067))
	period := e.Config.Constants.N("BLESS_DISAPPEAR_TIME")
	remaining := max(0, Get(r, 5067)-e.Sec())
	if period <= 0 || (remaining+period-1)/period >= row.N("add_max")+row.N("extra_max") {
		return Deny("blessing storage full")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(4067, Get(r, 4067)+1)
	r.Set(3067, e.Sec())
	r.Set(5067, max(e.Sec(), Get(r, 5067))+period)
	e.addBlessExp(r, e.Config.Constants.N("BLESS_AD_EXP"))
	return nil
}

func (e *Engine) addBlessExp(r *storage.Role, gain int64) {
	exp, level := Get(r, 1067)+gain, Get(r, 7067)
	for {
		row := e.Config.Get("Bless", level)
		if row.N("need_exp") <= 0 || exp < row.N("need_exp") || e.Config.Get("Bless", level+1) == nil {
			break
		}
		exp -= row.N("need_exp")
		level++
	}
	r.Set(1067, exp)
	r.Set(7067, level)
}

type BlessRecord struct {
	RoleID int64 `json:"roleId" msgpack:"roleId"`
	Time   int64 `json:"time" msgpack:"time"`
}

func (e *Engine) BlessRecords(r *storage.Role) ([]BlessRecord, error) {
	rows, err := readPrivate[[]BlessRecord](r, "bless:records")
	if rows == nil {
		rows = []BlessRecord{}
	}
	return rows, err
}

// Both participants must be held in one storage transaction.
func (e *Engine) BlessOther(actor, target *storage.Role) error {
	if actor.ID == target.ID || Get(actor, Key(2004, 961)) == 0 || Get(target, Key(2004, 961)) == 0 {
		return Deny("blessing target unavailable")
	}
	e.BlessSync(actor)
	e.BlessSync(target)
	if Get(actor, Key(2067, target.ID)) != 0 {
		return Deny("already blessed today")
	}
	count := int64(0)
	for key, value := range actor.Attributes {
		id, _ := strconv.ParseInt(key, 10, 64)
		if id >= 100000 && id%100000 == 2067 && gameconfig.Number(value) != 0 {
			count++
		}
	}
	if count >= e.Config.Constants.N("BLESS_DAILY_BLESS_COUNT") {
		return Deny("daily outgoing blessing limit")
	}
	period := e.Config.Constants.N("BLESS_DISAPPEAR_TIME")
	row := e.Config.Get("Bless", Get(target, 7067))
	remaining := max(0, Get(target, 5067)-e.Sec())
	if period <= 0 || (remaining+period-1)/period >= row.N("add_max")+row.N("extra_max") {
		return Deny("target blessing storage full")
	}
	if err := e.SettleProduction(target); err != nil {
		return err
	}
	actor.Set(Key(2067, target.ID), 1)
	actor.Set(Key(11067, target.ID), Get(actor, Key(11067, target.ID))+1)
	target.Set(Key(12067, actor.ID), Get(target, Key(12067, actor.ID))+1)
	target.Set(9067, e.Sec())
	target.Set(5067, max(e.Sec(), Get(target, 5067))+period)
	gain := max(0, min(e.Config.Constants.N("BLESS_PER_EXP"), e.Config.Constants.N("BLESS_DAILY_EXP_MAX")-Get(target, 8067)))
	e.addBlessExp(target, gain)
	target.Set(8067, Get(target, 8067)+gain)
	rows, err := e.BlessRecords(target)
	if err != nil {
		return err
	}
	rows = append(rows, BlessRecord{actor.ID, e.Sec()})
	limit := int(e.Config.Constants.N("BLESS_RECORD_COUNT"))
	if limit <= 0 {
		return Deny("invalid blessing record limit")
	}
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	return writePrivate(target, "bless:records", rows)
}
