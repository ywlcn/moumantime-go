package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) HouseUpgradeAll(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 6163)) == 0 {
		return nil, Deny("batch furniture upgrade locked")
	}
	result := []map[string]int64{}
	for _, item := range e.Config.Tables["HouseItem"] {
		if item.N("banType") != 0 && Get(r, Key(1300, item.N("tid"))) == 0 && Get(r, Key(13005, item.N("piece"))) == 0 {
			continue
		}
		id := item.N("tid")
		start := Get(r, Key(1300, id))
		for step := 0; step < 1000; step++ {
			lv := Get(r, Key(1300, id))
			if e.houseItemLevel(id, lv+1) == nil {
				break
			}
			cost := e.houseItemLevel(id, lv).N("cost")
			if lv == 0 {
				cost = e.Config.Get("HouseItemQuality", e.Config.Get("Item", id).N("quality")).N("active_count")
			}
			if cost <= 0 || Get(r, Key(13005, item.N("piece"))) < cost {
				break
			}
			if err := e.HouseItemUp(r, id, lv == 0); err != nil {
				return nil, err
			}
		}
		end := Get(r, Key(1300, id))
		if end > start {
			result = append(result, map[string]int64{"tid": id, "startLv": start, "endLv": end})
		}
	}
	return result, nil
}

func (e *Engine) houseItemLevel(id, lv int64) gameconfig.Row {
	quality := e.Config.Get("Item", id).N("quality")
	for _, row := range e.Config.Tables["HouseLevelUp"] {
		if row.N("quality") == quality && row.N("lv") == lv {
			return row
		}
	}
	return nil
}
func (e *Engine) HouseItemUp(r *storage.Role, id int64, activate bool) error {
	item := e.Config.Get("HouseItem", id)
	if item == nil || (item.N("banType") != 0 && Get(r, Key(1300, id)) == 0 && Get(r, Key(13005, item.N("piece"))) == 0) {
		return Deny("furniture unavailable")
	}
	lv := Get(r, Key(1300, id))
	if activate && lv > 0 {
		return nil
	}
	if !activate && lv == 0 {
		return Deny("furniture not active")
	}
	if e.houseItemLevel(id, lv+1) == nil {
		return Deny("furniture level limit")
	}
	cost := e.houseItemLevel(id, lv).N("cost")
	if lv == 0 {
		cost = e.Config.Get("HouseItemQuality", e.Config.Get("Item", id).N("quality")).N("active_count")
	}
	if cost <= 0 {
		return Deny("invalid furniture cost")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := Spend(r, item.N("piece"), cost); err != nil {
		return err
	}
	r.Set(Key(1300, id), lv+1)
	return nil
}
func (e *Engine) HouseLevel(r *storage.Role) error {
	lv := Get(r, 4300)
	row := e.Config.Get("HouseLv", lv)
	if row == nil || e.Config.Get("HouseLv", lv+1) == nil {
		return Deny("house level limit")
	}
	score := int64(0)
	for _, item := range e.Config.Tables["HouseItem"] {
		score += e.houseItemLevel(item.N("tid"), Get(r, Key(1300, item.N("tid")))).N("score")
	}
	if score < row.N("score") {
		return Deny("house score insufficient")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(4300, lv+1)
	return nil
}
func (e *Engine) HouseSuit(r *storage.Role, id int64) error {
	row := e.Config.Get("HouseSuit", id)
	lv := Get(r, Key(3300, id))
	if row == nil || lv < 0 || lv >= int64(len(row.A("need_lv"))) {
		return Deny("suit level limit")
	}
	if Get(r, Key(2004, 6125)) == 0 {
		return Deny("suits locked")
	}
	if err := e.Require(r, e.Config.Get("HouseSuitType", row.N("type"))["unlock_con"], 0); err != nil {
		return err
	}
	need := gameconfig.Number(row.A("need_lv")[lv])
	for _, item := range row.A("items") {
		if Get(r, Key(1300, gameconfig.Number(item))) < need {
			return Deny("suit furniture insufficient")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(3300, id), lv+1)
	return nil
}
func (e *Engine) HouseScene(r *storage.Role, id int64) error {
	row := e.Config.Get("HouseScene", id)
	if row == nil {
		return Deny("unknown house scene")
	}
	if Get(r, Key(18300, id)) > 0 {
		return nil
	}
	eligible := e.Require(r, row["unlock_con"], 0) == nil
	for _, item := range e.Config.Tables["HouseItem"] {
		if item.N("scene") != id || item.N("banType") != 0 {
			continue
		}
		quality := e.Config.Get("HouseItemQuality", e.Config.Get("Item", item.N("tid")).N("quality"))
		if Get(r, Key(1300, item.N("tid"))) > 0 || (quality.N("active_count") > 0 && Get(r, Key(13005, item.N("piece"))) >= quality.N("active_count")) {
			eligible = true
		}
	}
	if !eligible {
		return Deny("house scene locked")
	}
	r.Set(Key(18300, id), 1)
	return nil
}

type HousePlacement struct{ Scene, Slot, Item int64 }

func (e *Engine) HouseDraw(r *storage.Role, id, item, count int64) (any, error) {
	return e.houseDraw(r, id, item, count, false)
}
func (e *Engine) HouseAdDraw(r *storage.Role, id int64) (any, error) {
	day := (e.Sec() + 28800) / 86400
	if state(r)["house:ad:day"] != day {
		for _, row := range e.Config.Tables["HouseChapter"] {
			r.Set(Key(9300, row.N("tid")), 0)
		}
		state(r)["house:ad:day"] = day
	}
	if Get(r, Key(9300, id)) >= e.Config.Constants.N("HOUSE_AD_COUNT") {
		return nil, Deny("house ad quota exhausted")
	}
	row := e.Config.Get("HouseChapter", id)
	if row == nil {
		return nil, Deny("unknown house chapter")
	}
	award, err := e.houseDraw(r, id, row.N("cost_item"), 1, true)
	if err != nil {
		return nil, err
	}
	r.Set(Key(9300, id), Get(r, Key(9300, id))+1)
	return award, nil
}
func (e *Engine) houseDraw(r *storage.Role, id, item, count int64, free bool) (any, error) {
	row := e.Config.Get("HouseChapter", id)
	if row == nil || Get(r, Key(2004, 6124)) == 0 {
		return nil, Deny("house draw locked")
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return nil, err
	}
	if count != 1 && count != e.Config.Constants.N("HOUSE_BATCH_DRAW") {
		return nil, Deny("invalid house draw count")
	}
	allowed := item == row.N("cost_item")
	for _, other := range row.A("other_item") {
		if gameconfig.Number(other) == item {
			allowed = true
		}
	}
	if !allowed {
		return nil, Deny("invalid house draw currency")
	}
	if !free {
		if err := Spend(r, item, count); err != nil {
			return nil, err
		}
	}
	award := NewAward()
	for i := int64(0); i < count; i++ {
		if err := e.houseDrawReward(r, award, row, Get(r, Key(8300, id))+i+1); err != nil {
			return nil, err
		}
	}
	r.Set(Key(8300, id), Get(r, Key(8300, id))+count)
	r.Set(11300, Get(r, 11300)+count)
	params := make([]int64, len(award.IDs))
	for i, attr := range award.IDs {
		for _, f := range e.Config.Tables["HouseItem"] {
			if Key(13005, f.N("piece")) == attr {
				params[i] = f.N("tid")
				break
			}
		}
	}
	if err := e.astrologyTaskEvent(r, 357, count); err != nil {
		return nil, err
	}
	return map[string]any{"ids": award.IDs, "counts": award.Counts, "params": params}, nil
}

func (e *Engine) HouseShow(r *storage.Role, placements []HousePlacement) error {
	if len(placements) == 0 || len(placements) > 100 {
		return Deny("invalid furniture placements")
	}
	seen := map[int64]bool{}
	for _, p := range placements {
		row := e.Config.Get("HouseScene", p.Scene)
		valid := false
		for _, slot := range row.A("slot_list") {
			if gameconfig.Number(slot) == p.Slot {
				valid = true
			}
		}
		key := p.Scene*1000 + p.Slot
		if !valid || seen[key] || Get(r, Key(18300, p.Scene)) == 0 {
			return Deny("invalid house slot")
		}
		seen[key] = true
		if p.Item != 0 {
			item := e.Config.Get("HouseItem", p.Item)
			if item == nil || item.N("scene") != p.Scene || item.N("slot") != p.Slot || Get(r, Key(1300, p.Item)) == 0 {
				return Deny("furniture cannot be placed")
			}
		}
		r.Set(Key(2300, key), p.Item)
	}
	return nil
}
