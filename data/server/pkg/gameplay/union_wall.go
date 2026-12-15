package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// wallEffects derives skills from durable shared mileage; it never stacks them
// on login. A departed member's projected mileage is zero.
func (e *Engine) wallEffects(r *storage.Role, apply func(effect, arg, value int64) error) error {
	return e.cachedEffects(r, "fx:wall", e.collectWallEffects, apply)
}

func (e *Engine) collectWallEffects(r *storage.Role, apply func(effect, arg, value int64) error) error {
	if Get(r, 1052) == 0 {
		return nil
	}
	count := int64(len(e.Config.Tables["GreatWall"]))
	if count == 0 {
		return nil
	}
	total := e.levelByTotal(e.Config.Constants.N("GREATWALL_GATE_MILE"), Get(r, 21052))
	for _, wall := range e.Config.Tables["GreatWall"] {
		level := total / count
		if total%count >= wall.N("tid") {
			level++
		}
		level = min(level, e.Config.Constants.N("GREATWALL_SKILL_LV_MAX"))
		if level == 0 {
			continue
		}
		for _, raw := range wall.A("skills") {
			id := gameconfig.Number(raw)
			skill := e.Config.Get("Skill", id)
			value, err := e.SkillValue(id, level)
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

func (e *Engine) buildGreatWall(g *UnionData, roles map[string]*storage.Role, actor *storage.Role, args map[string]any) (*Award, error) {
	useItem, itemOK := args["useItem"].(bool)
	batch, batchOK := args["batch"].(bool)
	if !itemOK || !batchOK || batch && (!useItem || Get(actor, 34051) == 0) {
		return nil, Deny("invalid great wall construction mode")
	}
	n := int64(1)
	if batch {
		n = e.Config.Constants.N("GREAT_WALL_BATCH_COUNT")
	}
	maximum, err := e.CurveValue(e.Config.Constants.N("GREATWALL_GATE_MILE"), int64(len(e.Config.Tables["GreatWall"]))*e.Config.Constants.N("GREATWALL_SKILL_LV_MAX"))
	if err != nil {
		return nil, err
	}
	mile := e.Config.Constants.N("GREATWALL_BASE_BUILD_MILE") * n
	if n <= 0 || mile <= 0 || g.WallMile > maximum-mile {
		return nil, Deny("great wall maximum reached")
	}
	item, cost := int64(110097), e.Config.Constants.N("GREATWALL_COST")*n
	if !useItem {
		if Get(actor, 20051) >= e.Config.Constants.N("GREATWALL_DIAMOND_LIMIT") {
			return nil, Deny("daily great wall construction limit")
		}
		item = 101000
		cost, err = e.CurveValue(e.Config.Constants.N("GREATWALL_DIAMOND_COST"), Get(actor, 20051)+1)
		if err != nil {
			return nil, err
		}
	}
	if cost <= 0 || Get(actor, Key(13005, item)) < cost {
		return nil, Deny("insufficient great wall materials")
	}
	// Settle every member at the old rate before changing the shared bonus.
	for _, member := range g.Members {
		if err = e.SettleProduction(roles[member.Account]); err != nil {
			return nil, err
		}
	}
	if err = Spend(actor, item, cost); err != nil {
		return nil, err
	}
	award := NewAward()
	ids, counts := e.Config.Constants.A("GREATWALL_BUILD_AWARD"), e.Config.Constants.A("GREATWALL_BUILD_AWARD_COUNT")
	if len(ids) != len(counts) {
		return nil, Deny("invalid great wall rewards")
	}
	for i, raw := range ids {
		id, amount := gameconfig.Number(raw), gameconfig.Number(counts[i])*n
		if id == 101003 {
			value, err := e.fixedValue(actor, 4, gameconfig.Number(counts[i]))
			if err != nil {
				return nil, err
			}
			amount = value * n
		}
		if err = e.Grant(actor, award, id, amount); err != nil {
			return nil, err
		}
		if id == 101003 {
			actor.Set(2051, Get(actor, 2051)+amount)
			actor.Set(3051, Get(actor, 3051)+amount)
		}
	}
	if !useItem {
		actor.Set(20051, Get(actor, 20051)+1)
	}
	actor.Set(19051, e.Sec())
	state(actor)["union:wall-build-count"] += n
	if state(actor)["union:wall-build-count"] >= e.Config.Constants.N("GREAT_WALL_BATCH_UNLOCK_COUNT") {
		actor.Set(34051, true)
	}
	g.WallMile += mile
	if g.WallContributions == nil {
		g.WallContributions = map[int64]int64{}
	}
	g.WallContributions[actor.ID] += mile
	for i := int64(0); i < mile; i++ {
		g.WallBuilders = append([]int64{actor.ID}, g.WallBuilders...)
	}
	if limit := int(e.Config.Constants.N("GREATWALL_RECORD_NUM")); limit > 0 && len(g.WallBuilders) > limit {
		g.WallBuilders = g.WallBuilders[:limit]
	}
	return award, nil
}
