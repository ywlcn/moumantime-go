package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) UseAssistantFigure(r *storage.Role, id int64) error {
	row := e.Config.Get("AssistantFigure", id)
	item := e.Config.Get("Item", id)
	if row == nil || item == nil {
		return Deny("unknown assistant figure")
	}
	owned := false
	switch row.N("need") {
	case 1:
		owned = Get(r, 1007) >= row.N("param")
	case 0:
		// All seven recovered figures are permanent. Do not accept a timed
		// figure before its expiry/fallback lifecycle is implemented.
		owned = item.N("duration_time") == 0 && Get(r, Key(8161, id)) > 0
	}
	if !owned {
		return Deny("assistant figure locked")
	}
	r.Set(7161, id)
	return nil
}

// The client submits its entire stash across shop tabs, including an empty
// list to clear it. This stores preferences only, without buying or enabling
// a paid/trial automation entitlement.
func (e *Engine) SaveAssistantShop(r *storage.Role, entries []ShopEntry) error {
	if len(entries) > len(e.Config.Tables["Shop"]) {
		return Deny("too many assistant shop settings")
	}
	seen := map[int64]bool{}
	for _, entry := range entries {
		row := e.Config.Get("Shop", entry.ID)
		if row == nil || e.Config.Get("ButlerShop", row.N("type")) == nil || seen[entry.ID] || entry.Count < 1 || entry.Count > 1000 {
			return Deny("invalid assistant shop setting")
		}
		seen[entry.ID] = true
		// Like the client getBuyLimit, a preset uses the total period limit,
		// not today's remaining stock; actual buying rechecks stock and cost.
		limit := row.N("buy_limit")
		if curve := row.N("buy_stage_type"); curve > 0 {
			var err error
			limit, err = e.CurveValue(curve, Get(r, 5001))
			if err != nil {
				return err
			}
		}
		if (limit > 0 || row.N("buy_stage_type") > 0) && entry.Count > limit {
			return Deny("assistant shop count exceeds limit")
		}
	}
	for raw := range r.Attributes {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id%100000 == 1161 {
			r.Set(id, 0)
		}
	}
	for _, entry := range entries {
		r.Set(Key(1161, entry.ID), entry.Count)
	}
	return nil
}
