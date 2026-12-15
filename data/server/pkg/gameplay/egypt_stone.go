package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) EgyptStoneLevel(id, lv int64) gameconfig.Row {
	for _, row := range e.Config.Tables["StoneLv"] {
		if row.N("stone") == id && row.N("lv") == lv {
			return row
		}
	}
	return nil
}

func (e *Engine) UnlockEgyptStone(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("StoneConfig", id)
	if row == nil {
		return Deny("unknown Egypt tribute factory")
	}
	if Get(r, Key(5113, id)) > 0 {
		return nil
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	r.Set(Key(5113, id), 1)
	r.Set(Key(4113, id), e.Sec())
	r.Set(Key(47113, id), e.Sec())
	r.Set(Key(46113, id), e.Config.Constants.N("EGYPT_STONE_INIT_COUNT"))
	return nil
}

// Stored production uses hundredths of one tribute token, exactly as the
// original getStoneHarvestCount. Upgrade/claim settle whole old-rate minutes.
func (e *Engine) egyptAccumulateStone(r *storage.Role, id int64) error {
	row := e.Config.Get("StoneConfig", id)
	lv := Get(r, Key(5113, id))
	if row == nil || lv < 1 {
		return Deny("Egypt tribute factory locked")
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	now := e.Sec()
	at := Get(r, Key(4113, id))
	last := Get(r, Key(47113, id))
	if at == 0 || last == 0 {
		r.Set(Key(4113, id), now)
		r.Set(Key(47113, id), now)
		return nil
	}
	if now <= at {
		return nil
	}
	cap := e.Config.Constants.N("LEGEND_SETTLE_TIME_LIMIT")
	left := max(0, cap-max(0, at-last))
	seconds := min(now-at, left)
	minutes := seconds / 60
	rate, err := e.CurveValue(row.N("count"), lv)
	if err != nil {
		return err
	}
	if rate < 0 || rate > 9000000000000000/max(1, minutes) {
		return Deny("Egypt tribute overflow")
	}
	add := rate * minutes
	stored := Get(r, Key(46113, id))
	if stored > 9000000000000000-add {
		return Deny("Egypt tribute overflow")
	}
	r.Set(Key(46113, id), stored+add)
	r.Set(Key(6113, id), Get(r, Key(6113, id))+add)
	r.Set(Key(4113, id), now)
	return nil
}

func (e *Engine) LevelEgyptStone(r *storage.Role, id int64) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	row := e.Config.Get("StoneConfig", id)
	lv := Get(r, Key(5113, id))
	level := e.EgyptStoneLevel(id, lv)
	if row == nil || lv < 1 || lv >= row.N("max_lv") || level == nil || e.EgyptStoneLevel(id, lv+1) == nil {
		return Deny("Egypt tribute factory cannot upgrade")
	}
	if err := e.Require(r, level["con"], 0); err != nil {
		return err
	}
	if err := e.egyptAccumulateStone(r, id); err != nil {
		return err
	}
	if err := e.egyptSpendArrays(r, level.A("cost_item"), level.A("cost_count"), 1); err != nil {
		return err
	}
	r.Set(Key(5113, id), lv+1)
	return nil
}

func (e *Engine) SettleEgyptStone(r *storage.Role) (*Award, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	var total, item int64
	ids := []int64{}
	for _, row := range e.Config.Tables["StoneConfig"] {
		id := row.N("tid")
		if Get(r, Key(5113, id)) == 0 {
			continue
		}
		if item != 0 && item != row.N("item") {
			return nil, Deny("unsupported mixed Egypt tribute currency")
		}
		item = row.N("item")
		if err := e.egyptAccumulateStone(r, id); err != nil {
			return nil, err
		}
		total += Get(r, Key(46113, id))
		ids = append(ids, id)
	}
	amount := total / 100
	if cap := e.Config.Constants.N("EGYPT_TRIBUTE_MAX_VALUE"); cap > 0 {
		amount = min(amount, max(0, cap-Get(r, Key(13005, item))))
	}
	if amount <= 0 {
		return nil, Deny("Egypt tribute not ready")
	}
	a := NewAward()
	if err := e.Grant(r, a, item, amount); err != nil {
		return nil, err
	}
	consume := amount * 100
	for _, id := range ids {
		points := Get(r, Key(46113, id))
		used := min(points, consume)
		r.Set(Key(46113, id), points-used)
		consume -= used
		r.Set(Key(47113, id), e.Sec())
		r.Set(Key(4113, id), e.Sec())
	}
	return a, nil
}
