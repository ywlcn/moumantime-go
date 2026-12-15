package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) bookCost(table, field string, quality, level int64) gameconfig.Row {
	for _, row := range e.Config.Tables[table] {
		if row.N("quality") == quality && row.N(field) == level {
			return row
		}
	}
	return nil
}

// The local simulation snapshots completed condition units at activation.
// Later requests reconcile authoritative counters, never client-supplied progress.
func (e *Engine) bookUnits(r *storage.Role, row gameconfig.Row) (int64, error) {
	kind, args := Args(row["finish_con"])
	if kind == 9999 || row.N("max_con") == 0 {
		return 0, nil
	}
	if len(args) == 0 || gameconfig.Number(args[0]) <= 0 {
		return 0, Deny("invalid book condition")
	}
	v, err := e.Value(r, row["finish_con"])
	return max(0, v) / gameconfig.Number(args[0]), err
}

func (e *Engine) BookProgress(r *storage.Role, ids []int64) error {
	if Get(r, Key(2004, 5900)) == 0 || len(ids) == 0 || len(ids) > len(e.Config.Tables["Book"]) {
		return Deny("invalid book progress scope")
	}
	values := map[int64]int64{}
	for _, id := range ids {
		row := e.Config.Get("Book", id)
		if _, duplicate := values[id]; duplicate || row == nil || Get(r, Key(5163, id)) <= 0 {
			return Deny("invalid owned book")
		}
		units, err := e.bookUnits(r, row)
		if err != nil {
			return err
		}
		base := Get(r, Key(3163, id))
		values[id] = max(Get(r, Key(4163, id)), min(base+row.N("max_con"), max(base, units)))
	}
	for id, value := range values {
		r.Set(Key(4163, id), value)
	}
	return nil
}

func (e *Engine) BookDevelop(r *storage.Role, op string, id, count int64) error {
	if Get(r, Key(2004, 5900)) == 0 {
		return Deny("books locked")
	}
	if op == "suitLevelUp" {
		row := e.Config.Get("BookSuit", id)
		lv := Get(r, Key(7163, id))
		if row == nil || lv < 0 || lv >= int64(len(row.A("power"))) || lv >= int64(len(row.A("need_star"))) || len(row.A("books")) == 0 {
			return Deny("book suit unavailable")
		}
		for _, raw := range row.A("books") {
			bid := gameconfig.Number(raw)
			if Get(r, Key(5163, bid)) <= 0 || Get(r, Key(6163, bid)) < gameconfig.Number(row.A("need_star")[lv]) {
				return Deny("book suit stars insufficient")
			}
		}
		r.Set(Key(7163, id), lv+1)
		return nil
	}
	row := e.Config.Get("Book", id)
	if row == nil {
		return Deny("unknown book")
	}
	if err := e.Require(r, e.Config.Get("BookChapter", row.N("chapter"))["unlock_con"], 0); err != nil {
		return err
	}
	lv, star := Get(r, Key(5163, id)), Get(r, Key(6163, id))
	quality := e.Config.Get("Item", id).N("quality")
	switch op {
	case "active":
		if lv != 0 || star != 0 || row.N("piece_count") <= 0 {
			return Deny("book already active")
		}
		units, err := e.bookUnits(r, row)
		if err != nil {
			return err
		}
		if err = Spend(r, row.N("piece"), row.N("piece_count")); err != nil {
			return err
		}
		r.Set(Key(5163, id), 1)
		r.Set(Key(6163, id), 0)
		r.Set(Key(13163, id), true)
		r.Set(Key(3163, id), units)
		r.Set(Key(4163, id), units)
	case "levelUp":
		if lv <= 0 || count < 1 || count > 50 {
			return Deny("invalid book upgrade count")
		}
		costs := map[int64]int64{}
		for next := lv; next < lv+count; next++ {
			cost := e.bookCost("BookLevelCost", "level", quality, next)
			if cost == nil || e.bookCost("BookLevelCost", "level", quality, next+1) == nil || cost.N("cost_count") <= 0 {
				return Deny("book level limit")
			}
			costs[cost.N("cost_item")] += cost.N("cost_count")
		}
		for item, n := range costs {
			if Get(r, Key(13005, item)) < n {
				return Deny("insufficient book materials")
			}
		}
		for item, n := range costs {
			if err := Spend(r, item, n); err != nil {
				return err
			}
		}
		r.Set(Key(5163, id), lv+count)
	case "starUp":
		cost := e.bookCost("BookStarCost", "star", quality, star)
		if lv <= 0 || star < 0 || cost == nil || e.bookCost("BookStarCost", "star", quality, star+1) == nil || (!row.B("awake") && star >= e.Config.Constants.N("BOOK_STAR_LIMIT")) {
			return Deny("book star limit")
		}
		if err := e.Require(r, cost["con"], 0); err != nil {
			return err
		}
		item, n := cost.N("cost_item"), cost.N("cost_count")
		if cost.B("self") {
			item, n = row.N("piece"), cost.N("self_count")
		}
		if item <= 0 || n <= 0 {
			return Deny("invalid book star cost")
		}
		if err := Spend(r, item, n); err != nil {
			return err
		}
		r.Set(Key(6163, id), star+1)
	default:
		return Deny("unknown book operation")
	}
	return nil
}

func (e *Engine) bookEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, row := range e.Config.Tables["Book"] {
		id := row.N("tid")
		lv, star := Get(r, Key(5163, id)), Get(r, Key(6163, id))
		if lv <= 0 {
			continue
		}
		applyOne := func(effect, arg, value int64) error {
			ef := e.Config.Get("Effect", effect)
			if ef.N("range") == 9999 && ef.N("code_range") == 2 && len(row.A("giants")) > 0 {
				for _, giant := range row.A("giants") {
					if err := apply(effect, gameconfig.Number(giant), value); err != nil {
						return err
					}
				}
				return nil
			}
			return apply(effect, arg, value)
		}
		progress := min(row.N("max_con"), max(0, Get(r, Key(4163, id))-Get(r, Key(3163, id))))
		if err := applyOne(row.N("base_effect"), row.N("base_effect_param"), (row.N("base_value")+row.N("add_value")*progress)*lv); err != nil {
			return err
		}
		if star <= 0 {
			continue
		}
		for i, raw := range row.A("star_effect") {
			if i >= len(row.A("star_effect_value")) || i >= len(row.A("star_effect_param")) {
				return Deny("invalid book effect configuration")
			}
			v, err := e.CurveValue(gameconfig.Number(row.A("star_effect_value")[i]), star)
			if err != nil {
				return err
			}
			if err = applyOne(gameconfig.Number(raw), gameconfig.Number(row.A("star_effect_param")[i]), v); err != nil {
				return err
			}
		}
	}
	return nil
}
