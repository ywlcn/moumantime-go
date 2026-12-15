package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
)

// Combination levels are server-owned and saved with the role. The client has
// no deployment condition for these rows; acquired skills apply to its team.
func (e *Engine) combinationCombatSkills(r *storage.Role) []battle.ExtraSkill {
	out := []battle.ExtraSkill{}
	for _, row := range e.Config.Tables["GiantCombinationSkillLv"] {
		if row.N("fight_skill") > 0 && row.N("skill_lv") == Get(r, Key(1167, row.N("skill_id"))) {
			out = append(out, battle.ExtraSkill{Tid: row.N("fight_skill"), Level: row.N("fight_skill_lv")})
		}
	}
	return out
}
