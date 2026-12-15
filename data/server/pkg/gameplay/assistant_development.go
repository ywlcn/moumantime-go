package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type AssistantSwitch struct {
	ID   int64
	Open bool
}

func (e *Engine) UpgradeAssistantFigure(r *storage.Role, id int64) error {
	row, item := e.Config.Get("AssistantFigure", id), e.Config.Get("Item", id)
	lv := Get(r, Key(8161, id))
	if row == nil || item == nil || row.N("need") != 0 || item.N("duration_time") != 0 || lv < 0 || lv >= 1000000 {
		return Deny("assistant figure cannot upgrade")
	}
	for _, raw := range row.A("skills") {
		if _, err := e.SkillValue(gameconfig.Number(raw), lv+1); err != nil {
			return err
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := Spend(r, id, 1); err != nil {
		return err
	}
	r.Set(Key(8161, id), lv+1)
	return e.MateDerived(r)
}

func (e *Engine) SaveAssistantSwitches(r *storage.Role, entries []AssistantSwitch) error {
	if len(entries) > len(e.Config.Tables["ButlerFun"]) {
		return Deny("too many assistant switches")
	}
	seen := map[int64]bool{}
	for _, entry := range entries {
		row := e.Config.Get("ButlerFun", entry.ID)
		if row == nil || seen[entry.ID] {
			return Deny("invalid assistant function")
		}
		seen[entry.ID] = true
		if entry.Open {
			if err := e.Require(r, row["unlock_con"], 0); err != nil {
				return err
			}
			if err := e.Require(r, e.Config.Get("ButlerType", row.N("belong"))["unlock_con"], 0); err != nil {
				return err
			}
			if id := row.N("limitTimePrivilege"); id > 0 && Get(r, Key(2096, id)) == 0 && Get(r, Key(1096, id)) <= e.Sec() {
				return Deny("assistant privilege inactive")
			}
		}
	}
	for _, entry := range entries {
		r.Set(Key(3161, entry.ID), entry.Open)
	}
	return nil
}

func (e *Engine) StartAssistantTrial(r *storage.Role) error {
	version, seconds := e.Config.Constants.N("ASSISTANT_VERSION"), e.Config.Constants.N("ASSISTANT_TRY_TIME")
	if version <= 0 || seconds <= 0 || Get(r, Key(6161, version)) != 0 {
		return Deny("assistant trial already used")
	}
	if Get(r, 1025) >= e.Sec() {
		return Deny("assistant month card already active")
	}
	r.Set(Key(6161, version), e.Sec())
	return nil
}

func (e *Engine) assistantFigureEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, row := range e.Config.Tables["AssistantFigure"] {
		lv := Get(r, Key(8161, row.N("tid")))
		if lv <= 0 {
			continue
		}
		for _, raw := range row.A("skills") {
			id := gameconfig.Number(raw)
			skill := e.Config.Get("Skill", id)
			value, err := e.SkillValue(id, lv)
			if err != nil {
				return err
			}
			if err = apply(skill.N("effect"), skill.N("effect_arg"), value); err != nil {
				return err
			}
		}
	}
	return nil
}
