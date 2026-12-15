package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) GiantWine(r *storage.Role, id, item int64, reset bool) (any, error) {
	giant := e.Config.Get("Giant", id)
	if giant == nil || Get(r, Key(1022, id)) == 0 {
		return nil, Deny("giant not owned")
	}
	lv := Get(r, Key(26022, id))
	row := e.Config.Get("GiveWineLevel", lv)
	if row == nil {
		return nil, Deny("invalid wine level")
	}
	if reset {
		award := NewAward()
		if lv == 0 {
			return award, nil
		}
		var total int64
		for n := int64(0); n < lv; n++ {
			total += e.Config.Get("GiveWineLevel", n).N("cost_count")
		}
		for _, v := range e.Config.Tables["GiveWineType"] {
			if v.N("soldier_type") == giant.N("soldier_type") {
				item = v.N("tid")
				break
			}
		}
		if item == 0 {
			return nil, Deny("missing wine type")
		}
		if err := Spend(r, e.Config.Constants.N("GIANT_GIVE_WINE_RESET_COST"), e.Config.Constants.N("GIANT_GIVE_WINE_RESET_COST_COUNT")); err != nil {
			return nil, err
		}
		if err := e.Grant(r, award, item, total); err != nil {
			return nil, err
		}
		r.Set(Key(26022, id), 0)
		return award, nil
	}
	if e.Config.Get("GiveWineLevel", lv+1) == nil || e.Config.Get("GiveWineType", item).N("soldier_type") != giant.N("soldier_type") {
		return nil, Deny("wine type or level unavailable")
	}
	if Get(r, Key(2022, id)) < row.N("giant_lv_limit") {
		return nil, Deny("giant level too low")
	}
	for _, con := range row.A("upgrade_con") {
		if err := e.Require(r, con, 0); err != nil {
			return nil, err
		}
	}
	if row.N("cost_count") <= 0 {
		return nil, Deny("invalid wine cost")
	}
	if err := Spend(r, item, row.N("cost_count")); err != nil {
		return nil, err
	}
	r.Set(Key(26022, id), lv+1)
	return map[string]any{}, nil
}

func (e *Engine) GiantNode(r *storage.Role, id int64) error {
	node := e.Config.Get("GiantNode", id)
	stage := e.Config.Get("GiantStage", node.N("stage"))
	giant := stage.N("giant")
	if node == nil || stage == nil || Get(r, Key(1022, giant)) == 0 {
		return Deny("node unavailable")
	}
	if Get(r, Key(29022, id)) > 0 {
		return nil
	}
	if err := e.Require(r, stage["show_con"], 0); err != nil {
		return err
	}
	for _, other := range e.Config.Tables["GiantStage"] {
		if other.N("giant") == giant && other.N("stage") == stage.N("stage")-1 {
			for _, raw := range other.A("node_list") {
				if Get(r, Key(29022, gameconfig.Number(raw))) == 0 {
					return Deny("previous stage incomplete")
				}
			}
		}
	}
	for _, raw := range node.A("pre") {
		if Get(r, Key(29022, gameconfig.Number(raw))) == 0 {
			return Deny("previous node incomplete")
		}
	}
	cost := e.Config.Get("GiantQualityUp", giant).N("cost_item")
	if cost <= 0 || node.N("cost_count") <= 0 {
		return Deny("invalid node cost")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := Spend(r, cost, node.N("cost_count")); err != nil {
		return err
	}
	r.Set(Key(29022, id), 1)
	complete := true
	for _, raw := range stage.A("node_list") {
		if Get(r, Key(29022, gameconfig.Number(raw))) == 0 {
			complete = false
		}
	}
	if complete {
		r.Set(Key(28022, giant), stage.N("stage"))
		if ef := stage.N("unlock_effect"); ef > 0 {
			r.Set(Key(27022, giant), ef)
		}
	}
	return nil
}

func (e *Engine) GiantCombination(r *storage.Role, id int64) error {
	skill := e.Config.Get("GiantCombinationSkill", id)
	if skill == nil {
		return Deny("unknown combination skill")
	}
	lv := Get(r, Key(1167, id))
	var next gameconfig.Row
	for _, row := range e.Config.Tables["GiantCombinationSkillLv"] {
		if row.N("skill_id") == id && row.N("skill_lv") == lv+1 {
			next = row
			break
		}
	}
	if next == nil {
		return Deny("combination level limit")
	}
	var count int64
	for _, member := range e.Config.Tables["GiantCombinationMember"] {
		gid := member.N("giant")
		if member.N("group") == skill.N("combination_tid") && Get(r, Key(1022, gid)) > 0 && Get(r, Key(8022, gid)) >= next.N("star") {
			count++
		}
	}
	if count < max(skill.N("member_count"), next.N("star_count")) {
		return Deny("combination members not ready")
	}
	r.Set(Key(1167, id), lv+1)
	return nil
}
