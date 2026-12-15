package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// One paid tactic uses real actor giant power as a total damage budget. Targeted
// mode assigns it to one enemy; horizontal mode divides it over actual enemies.
// Ordinary attacks keep their existing energy/payment path unchanged.
func (e *Engine) UnionAreaWarDragon(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 820 {
		return nil, Deny("invalid territory dragon activity")
	}
	_, phase := e.unionAreaWarStage()
	if phase != 3 {
		return nil, Deny("territory tactic outside siege")
	}
	if _, err := e.UnionAreaWarReports(shared, actor, players, "group_count", gameconfig.Row{"activityId": 820}); err != nil {
		return nil, err
	}
	power := Get(actor, 61099)
	if power <= 0 || power > 9007199254740991 {
		return nil, Deny("territory tactic requires real giant power")
	}
	w, err := e.unionAreaWarWorld(shared, players, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	idx := -1
	for i, v := range w.Entries {
		if v.Union == own.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, Deny("territory tactic qualification missing")
	}
	if _, err = e.unionAreaWarAdvanceRound(shared, w, players); err != nil {
		return nil, err
	}
	target := args.N("targetUnionId")
	round, _ := e.unionAreaWarStage()
	targets := []int64{}
	for i, v := range w.Entries {
		if i/7 != idx/7 || v.Union == own.ID || int64(i) >= unionAreaWarCutoff || target != 0 && target != v.Union {
			continue
		}
		g := u.Guilds[v.Union]
		if g == nil {
			return nil, Deny("territory enemy guild unavailable")
		}
		city, er := e.unionAreaWarEnsureCity(shared, w, players, g, &v)
		if er != nil {
			return nil, er
		}
		if city.CurHP > 0 && (round != 3 || city.Up) {
			targets = append(targets, v.Union)
		}
	}
	if len(targets) == 0 {
		return nil, Deny("territory tactic has no eligible enemy")
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i] < targets[j] })
	if power < int64(len(targets)) {
		return nil, Deny("territory tactic power too small")
	}
	if err = Spend(actor, 101000, 10); err != nil {
		return nil, err
	}
	total, kills := int64(0), int64(0)
	results := []any{}
	award := NewAward()
	before, after := int64(0), int64(0)
	for i, uid := range targets {
		budget := power / int64(len(targets))
		if int64(i) < power%int64(len(targets)) {
			budget++
		}
		call, er := e.UnionAreaWarScene(shared, actor, players, "call", gameconfig.Row{"activityId": 820, "defendUnionId": uid})
		if er != nil {
			return nil, er
		}
		def := call.(map[string]any)["defenderInfo"].(*UnionAreaWarDefender)
		cityKey := fmt.Sprintf("union-area-war:city:%d:%d", w.ServerID, uid)
		city, er := readPrivate[*UnionAreaWarCity](shared, cityKey)
		if er != nil {
			return nil, er
		}
		if city == nil {
			return nil, Deny("territory tactic city missing")
		}
		cityBefore := city.CurHP
		out, er := e.unionAreaWarAttackBudget(shared, actor, players, gameconfig.Row{"activityId": 820, "defendUnionId": uid, "defendId": def.RoleID}, budget)
		if er != nil {
			return nil, er
		}
		v := out.(map[string]any)
		if gameconfig.Number(v["ret"]) != 0 {
			return nil, Deny("territory tactic attack rejected")
		}
		damage := v["realDamage"].(int64)
		total += damage
		if i == 0 {
			before = cityBefore
			after = cityBefore - damage
		}
		aw := v["awardData"].(*Award)
		award.IDs = append(award.IDs, aw.IDs...)
		award.Counts = append(award.Counts, aw.Counts...)
		result := v["playerInfo"].([]any)[0].(map[string]any)
		giantKills := int64(0)
		for _, g := range result["hurtHp"].([]territoryGiant) {
			if g.InitHP > 0 && g.HP == 0 {
				giantKills++
			}
		}
		if def.LeftHP-damage <= 0 {
			kills++
		}
		name := ""
		for _, r := range players {
			if r.ID == def.RoleID {
				name, _ = r.Attributes["7001"].(string)
				break
			}
		}
		results = append(results, map[string]any{"unionId": uid, "playerId": def.RoleID, "playerName": name, "killGiantCount": giantKills})
	}
	return map[string]any{"ret": 0, "dragonAttackTargetId": targets[0], "leftUnionHp": before, "curUnionHp": after, "totalDamage": total, "killCount": kills, "killResultList": results, "showReward": award}, nil
}

func territoryDragonParams(v map[string]string) {
	v["UNION_AREA_WAR_MAMMON_HELP_CONSUME"] = "101000=10"
	v["UNION_AREA_WAR_MAMMON_HELP_EFFECT_TYPE"] = "1"
	v["UNION_AREA_WAR_MAMMON_HELP_EFFECT_TYPE_HEZONG"] = "0|0"
	v["UNION_AREA_WAR_MAMMON_HELP_EFFECT_TYPE_LIANHENG"] = "0|0"
	v["UNION_AREA_WAR_MAMMON_HELP_EFFECT_LIMIT"] = "1"
	v["UNION_AREA_WAR_DRAGON_REWARD"] = "101000=1"
}
