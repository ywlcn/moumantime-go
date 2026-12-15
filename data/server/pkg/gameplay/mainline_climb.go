package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local ladder uses configured robots only; it never changes another player's rank.
func (e *Engine) ClimbMatches(r *storage.Role) ([]any, error) {
	if Get(r, Key(2004, 114)) == 0 {
		return nil, Deny("climb locked")
	}
	maxRank := e.Config.Constants.N("CLIMB_RANK_MAX")
	current := Get(r, 1036)
	if current == 0 {
		current = maxRank + 1
	}
	out := []any{}
	for i := int64(1); i <= e.Config.Constants.N("CLIMB_MATCH_COUNT"); i++ {
		rank := max(1, current-i)
		row := e.Config.Get("ClimbRank", rank)
		if row == nil {
			continue
		}
		out = append(out, map[string]any{"rank": rank, "roleId": -(rank*1000 + 1), "power": row.N("power")})
		if rank == 1 {
			break
		}
	}
	return out, nil
}

func (e *Engine) ClimbFight(r *storage.Role, rank, count, target int64) (any, error) {
	if Get(r, Key(2004, 114)) == 0 || count < 1 || count > e.Config.Constants.N("CLIMB_QUICK_MAX") || (target != 0 && target != -(rank*1000+1)) {
		return nil, Deny("invalid local climb fight")
	}
	row := e.Config.Get("ClimbRank", rank)
	if row == nil {
		return nil, Deny("unknown climb opponent")
	}
	current := Get(r, 1036)
	if current == 0 {
		current = e.Config.Constants.N("CLIMB_RANK_MAX") + 1
	}
	if rank < max(1, current-e.Config.Constants.N("CLIMB_MATCH_COUNT")) {
		return nil, Deny("climb opponent outside match range")
	}
	if err := Spend(r, e.Config.Constants.N("CLIMB_FIGHT_COST"), count*e.Config.Constants.N("CLIMB_FIGHT_COST_COUNT")); err != nil {
		return nil, err
	}
	own, enemy, err := e.configuredGiantListTeams(r, row)
	if err != nil {
		return nil, err
	}
	return e.finishClimbFight(r, rank, count, own, enemy)
}

// Shared configured-robot combat model; no ladder or reward state is changed here.
func (e *Engine) configuredGiantListTeams(r *storage.Role, row gameconfig.Row) (battle.Team, battle.Team, error) {
	own, enemy := battle.Team{Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}, battle.Team{}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 {
			return own, enemy, Deny("giant not owned")
		}
		if err := e.Require(r, slot["need_con"], 0); err != nil {
			return own, enemy, err
		}
		g, err := e.combatGiant(r, id, slot.N("tid"))
		if err != nil {
			return own, enemy, err
		}
		own.Giants = append(own.Giants, g)
		own.HP += g.HP
		own.Attack += g.Attack
	}
	if len(own.Giants) == 0 {
		return own, enemy, Deny("deploy giants first")
	}
	for i, raw := range row.A("giant_list") {
		id := gameconfig.Number(raw)
		g, err := e.combatGiant(&storage.Role{Attributes: map[string]any{}}, id, int64(i+1))
		if err != nil {
			return own, enemy, err
		}
		// Config exposes total power but not exact combat attributes: local 10:1 HP/attack ratio.
		g.Attack = max(1, row.N("power")/int64(len(row.A("giant_list")))/10)
		g.HP = g.Attack * 10
		g.MaxHP = g.HP
		enemy.Giants = append(enemy.Giants, g)
		enemy.Attack += g.Attack
		enemy.HP += g.HP
	}
	if err := e.companionTeam(r, &own); err != nil {
		return own, enemy, err
	}
	if len(enemy.Giants) == 0 {
		return own, enemy, Deny("missing configured opponent")
	}
	return own, enemy, nil
}

func (e *Engine) finishClimbFight(r *storage.Role, rank, count int64, own, enemy battle.Team) (any, error) {
	award := NewAward()
	var result battle.Result
	for i := int64(0); i < count; i++ {
		state(r)["climb:attempt"]++
		res, err := battle.Run(e.Config, own, enemy, r.ID^rank^state(r)["climb:attempt"])
		if err != nil {
			return nil, err
		}
		result = res
		state(r)["climb:participated:day"] = 1
		state(r)["climb:participated:week"] = 1
		records, err := e.ClimbReports(r)
		if err != nil {
			return nil, err
		}
		records = append(records, map[string]any{"roleId": r.ID, "targetId": -(rank*1000 + 1), "rank": Get(r, 1036), "targetRank": rank, "time": e.Sec() * 1000, "win": res.Win, "reportId": res.ReportID, "result": res})
		if len(records) > 30 {
			records = records[len(records)-30:]
		}
		if err := writePrivate(r, "climb:records", records); err != nil {
			return nil, err
		}
		r.Set(10036, Get(r, 10036)+1)
		r.Set(11036, e.Sec())
		rewardType := int64(5)
		if res.Win {
			rewardType = 4
			if Get(r, 1036) == 0 || rank < Get(r, 1036) {
				r.Set(1036, rank)
			}
			if Get(r, 3036) == 0 || rank < Get(r, 3036) {
				r.Set(3036, rank)
			}
		}
		for _, reward := range e.Config.Tables["ClimbReward"] {
			if reward.N("type") == rewardType {
				if err := e.grantLists(r, award, reward.A("reward"), reward.A("reward_count")); err != nil {
					return nil, err
				}
			}
		}
	}
	stage := int64(1)
	for _, s := range e.Config.Tables["ClimbStage"] {
		if Get(r, 1036) > 0 && s.N("rank") >= Get(r, 1036) {
			stage = s.N("tid")
		}
	}
	r.Set(18036, stage)
	return map[string]any{"result": result.Win, "report": result, "awards": award, "roleId": -(rank*1000 + 1)}, nil
}
