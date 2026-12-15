package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) ActivateAchievement(r *storage.Role, id int64) (*Award, error) {
	a := NewAward()
	row := e.Config.Get("Achieve", id)
	if row == nil || Get(r, Key(2004, 106)) == 0 || Get(r, 1007) < row.N("age") {
		return nil, Deny("achievement locked")
	}
	if Get(r, Key(2035, id)) != 0 {
		return a, nil
	}
	if err := Spend(r, row.N("cost_item"), row.N("cost_count")); err != nil {
		return nil, err
	}
	if err := e.achievementAward(r, a, row.A("reward_item"), row.A("reward_value")); err != nil {
		return nil, err
	}
	r.Set(Key(2035, id), 1)
	return a, nil
}

type AchievementTarget struct{ Type, Index int64 }

// The cfg556 export omits type. TbAchieveTask's Type index groups match
// con[0] for all 439 rows; index is the consecutive stage within that group.
func (e *Engine) AchievementTasks(r *storage.Role, targets []AchievementTarget) (*Award, error) {
	if Get(r, Key(2004, 106)) == 0 || len(targets) == 0 || len(targets) > len(e.Config.Tables["AchieveTaskType"]) {
		return nil, Deny("invalid achievement tasks")
	}
	// 丰碑 reads live team power / mate charm / prod worth. Refresh derived
	// attrs so claim matches what the client already displayed. A rebuild with
	// no giants must not discard the team power already shown to the player.
	teamBefore := Get(r, 49099)
	if err := e.MateDerived(r); err != nil {
		return nil, err
	}
	if err := e.CombatDerived(r); err != nil {
		return nil, err
	}
	if err := e.PowerDerived(r); err != nil {
		return nil, err
	}
	if Get(r, 49099) > teamBefore {
		teamBefore = Get(r, 49099)
	}
	byType := map[int64]map[int64]gameconfig.Row{}
	for _, row := range e.Config.Tables["AchieveTask"] {
		kind, _ := Args(row["con"])
		if byType[kind] == nil {
			byType[kind] = map[int64]gameconfig.Row{}
		}
		byType[kind][row.N("index")] = row
	}
	seen := map[int64]bool{}
	for _, target := range targets {
		rows := byType[target.Type]
		if seen[target.Type] || target.Index <= 0 || rows[target.Index] == nil {
			return nil, Deny("invalid achievement task target")
		}
		seen[target.Type] = true
		for i := Get(r, Key(12035, target.Type)) + 1; i <= target.Index; i++ {
			if rows[i] == nil {
				return nil, Deny("missing achievement stage")
			}
		}
	}
	// The client claims every type in one request and hides a refusal.
	// One category asking past its real progress must not discard the others.
	a := NewAward()
	granted := false
	for _, target := range targets {
		rows := byType[target.Type]
		claimed := Get(r, Key(12035, target.Type))
		last := claimed
		for i := claimed + 1; i <= target.Index; i++ {
			if err := e.achievementRequire(r, rows[i]["con"], teamBefore); err != nil {
				if !IsRefusal(err) {
					return nil, err
				}
				break
			}
			if err := e.achievementAward(r, a, rows[i].A("award_item"), rows[i].A("award_count")); err != nil {
				return nil, err
			}
			last = i
			granted = true
		}
		if last > claimed {
			r.Set(Key(12035, target.Type), last)
		}
	}
	if !granted {
		return nil, Deny("condition not satisfied")
	}
	return a, nil
}

// Condition 48 is the client's live team-power prop. Car star percent and
// unlocked car attack percents are part of that prop, while 49099 stays the
// combat value and is not rewritten here.
func (e *Engine) achievementRequire(r *storage.Role, con any, teamBase int64) error {
	kind, args := Args(con)
	if kind != 48 {
		return e.Require(r, con, 0)
	}
	target := int64(999999999)
	if len(args) > 0 {
		target = gameconfig.Number(args[0])
	}
	if live := Get(r, 49099); live > teamBase {
		teamBase = live
	}
	if e.scaleTeamPower(r, teamBase) < target {
		return Deny("condition not satisfied")
	}
	return nil
}

func (e *Engine) scaleTeamPower(r *storage.Role, base int64) int64 {
	if base <= 0 {
		return base
	}
	rate := int64(0)
	if row := e.carLevel(r); row != nil && row.N("dmg_hp_rate") > 0 {
		rate += row.N("dmg_hp_rate")
	}
	for _, car := range e.Config.Tables["Car"] {
		if Get(r, Key(1098, car.N("tid"))) == 0 {
			continue
		}
		values := car.A("effect_value")
		if len(values) == 0 {
			continue
		}
		rate += gameconfig.Number(values[0])
	}
	if rate <= 0 || rate > 10000000 || base > 9007199254740991/(1000+rate) {
		return base
	}
	return base * (1000 + rate) / 1000
}

func (e *Engine) achievementAward(r *storage.Role, a *Award, ids, counts []any) error {
	if len(ids) != len(counts) {
		return Deny("invalid achievement reward configuration")
	}
	for i, id := range ids {
		if err := e.Grant(r, a, gameconfig.Number(id), gameconfig.Number(counts[i])); err != nil {
			return err
		}
	}
	return nil
}
