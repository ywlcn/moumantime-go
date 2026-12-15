package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) GiantEquipment(r *storage.Role, op string, id, link int64) error {
	row := e.Config.Get("GiantEquip", id)
	if row == nil || Get(r, Key(1022, id)) == 0 {
		return Deny("equipment unavailable")
	}
	if op == "equipUnlock" {
		if Get(r, Key(23022, id)) == 0 {
			if err := e.Require(r, row["unlock_con"], 0); err != nil {
				return err
			}
			r.Set(Key(23022, id), 1)
		}
		// The seal page treats level 0 as locked, so the first level is the unlock itself.
		if Get(r, Key(21022, id)) == 0 {
			r.Set(Key(21022, id), 1)
		}
		return nil
	}
	if Get(r, Key(23022, id)) == 0 {
		return Deny("equipment locked")
	}
	if op == "equipLv" {
		lv := Get(r, Key(21022, id))
		if lv >= row.N("lv_max") {
			return Deny("equipment level limit")
		}
		cost, err := e.CurveValue(row.N("lv_cost_com"), lv)
		if err != nil {
			return err
		}
		if cost < 0 || (cost == 0 && lv > 0) {
			return Deny("invalid equipment cost")
		}
		if err = Spend(r, row.N("lv_cost"), cost); err != nil {
			return err
		}
		r.Set(Key(21022, id), lv+1)
		return nil
	}
	if Get(r, Key(21022, id)) == 0 {
		return Deny("activate equipment first")
	}
	if link == id || (link != 0 && (e.Config.Get("Giant", link) == nil || e.Config.Get("GiantEquip", link) != nil || Get(r, Key(1022, link)) == 0)) {
		return Deny("invalid equipment link")
	}
	for _, other := range e.Config.Tables["GiantEquip"] {
		if link != 0 && other.N("tid") != id && Get(r, Key(22022, other.N("tid"))) == link {
			return Deny("giant already linked")
		}
	}
	// Prevent cycles in inherited statistics, including reciprocal links.
	for seen, n := 0, link; n != 0; seen++ {
		if n == id || seen > len(e.Config.Tables["GiantEquip"]) {
			return Deny("cyclic equipment link")
		}
		n = Get(r, Key(22022, n))
	}
	old := Get(r, Key(22022, id))
	if old != 0 {
		r.Set(Key(35022, old), 0)
	}
	r.Set(Key(22022, id), link)
	if link != 0 {
		r.Set(Key(35022, link), id)
	}
	return nil
}

// reconcileGiantEquip repairs seals that were marked unlocked while their level stayed 0.
// The client hides every button on that page until the level is at least 1.
func (e *Engine) reconcileGiantEquip(r *storage.Role) {
	for _, row := range e.Config.Tables["GiantEquip"] {
		id := row.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		if Get(r, Key(23022, id)) == 0 {
			if e.Require(r, row["unlock_con"], 0) != nil {
				continue
			}
			r.Set(Key(23022, id), 1)
		}
		if Get(r, Key(21022, id)) == 0 {
			r.Set(Key(21022, id), 1)
		}
	}
}

func (e *Engine) GiantSkin(r *storage.Role, op string, id int64) error {
	if op == "changeDefaultSkin" {
		if Get(r, Key(1022, id)) == 0 {
			return Deny("giant not unlocked")
		}
		r.Set(Key(19022, id), 0)
		return nil
	}
	row := e.Config.Get("GiantSkin", id)
	if row == nil || Get(r, Key(1022, row.N("giant"))) == 0 {
		return Deny("skin unavailable")
	}
	if op == "skinLevelUp" {
		if row.N("need_item") <= 0 || row.N("need_count") <= 0 {
			return Deny("default skin cannot upgrade")
		}
		if Get(r, Key(18022, id)) >= 1000000 {
			return Deny("skin level limit")
		}
		if err := e.SettleProduction(r); err != nil {
			return err
		}
		if err := Spend(r, row.N("need_item"), row.N("need_count")); err != nil {
			return err
		}
		r.Set(Key(18022, id), Get(r, Key(18022, id))+1)
		return nil
	}
	if row.N("need_item") > 0 && Get(r, Key(18022, id)) == 0 {
		return Deny("skin not owned")
	}
	index := int64(0)
	for _, skin := range e.Config.Tables["GiantSkin"] {
		if skin.N("giant") == row.N("giant") {
			if skin.N("tid") == id {
				r.Set(Key(19022, row.N("giant")), index)
				return nil
			}
			index++
		}
	}
	return Deny("unknown skin index")
}

func (e *Engine) Godhood(r *storage.Role, op string, id, count int64) (any, error) {
	if e.Config.Get("GiantGodhood", id) == nil || Get(r, Key(1022, id)) == 0 {
		return nil, Deny("godhood unavailable")
	}
	stage := max(int64(1), Get(r, Key(47022, id)))
	lv := Get(r, Key(46022, id))
	engraving := Get(r, Key(50022, id))
	row := e.Config.Get("GiantGodhoodStage", stage)
	if row == nil {
		return nil, Deny("invalid godhood stage")
	}
	switch op {
	case "godhoodUp":
		if count < 1 || count > 10 {
			return nil, Deny("invalid godhood count")
		}
		count = min(count, row.N("max_level")-lv)
		if count <= 0 {
			return nil, Deny("godhood stage limit")
		}
		var cost int64
		for n := int64(1); n <= count; n++ {
			next := e.Config.Get("GiantGodhoodLv", lv+n)
			if next == nil || next.N("need_stage") != stage {
				return nil, Deny("invalid godhood level")
			}
			cost += next.N("cost_count")
		}
		if cost <= 0 {
			return nil, Deny("invalid godhood cost")
		}
		if err := Spend(r, e.Config.Constants.N("GIANT_GODHOOD_COST_ITEM"), cost); err != nil {
			return nil, err
		}
		r.Set(Key(46022, id), lv+count)
	case "godhoodEngravingUp":
		current := e.Config.Get("GiantGodhoodEngraving", engraving)
		if lv < e.Config.Constants.N("GIANT_GODHOOD_ENGRAVING_OPEN_LEVEL") || current == nil || e.Config.Get("GiantGodhoodEngraving", engraving+1) == nil || Get(r, Key(8022, id)) < current.N("need_star") {
			return nil, Deny("engraving locked")
		}
		if err := Spend(r, e.Config.Constants.N("GIANT_ENGRAVING_COST_ITEM"), current.N("cost_count")); err != nil {
			return nil, err
		}
		r.Set(Key(50022, id), engraving+1)
	case "godhoodPromote", "godhoodFight":
		next := e.Config.Get("GiantGodhoodStage", stage+1)
		if next == nil || lv < row.N("max_level") || engraving < next.N("need_engraving_level") {
			return nil, Deny("godhood promotion locked")
		}
		cleared := Get(r, Key(48022, id))
		if op == "godhoodPromote" {
			if cleared < 4 {
				return nil, Deny("defeat four demons first")
			}
			r.Set(Key(47022, id), stage+1)
			r.Set(Key(48022, id), 0)
			return map[string]any{}, nil
		}
		if cleared >= 4 {
			return nil, Deny("demons already defeated")
		}
		demon := e.Config.Get("GiantGodhoodDemon", stage*10+cleared+1)
		if demon == nil {
			return nil, Deny("missing demon")
		}
		own := battle.Team{Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
		for _, slot := range e.Config.Tables["GiantTeam"] {
			if slot.N("type") != 0 {
				continue
			}
			gid := Get(r, Key(1024, slot.N("tid")))
			if gid == 0 {
				continue
			}
			if Get(r, Key(1022, gid)) == 0 {
				return nil, Deny("invalid giant team")
			}
			g, err := e.combatGiant(r, gid, slot.N("tid"))
			if err != nil {
				return nil, err
			}
			own.Giants = append(own.Giants, g)
			own.HP += g.HP
			own.Attack += g.Attack
		}
		if len(own.Giants) == 0 {
			return nil, Deny("deploy giants first")
		}
		enemy := battle.Team{}
		for i, raw := range demon.A("giant_effect_list") {
			ef := e.Config.Get("GiantEffect", gameconfig.Number(raw))
			g, err := e.combatGiant(r, ef.N("giant"), int64(i+1))
			if err != nil {
				return nil, err
			}
			g.Attack = max(1, demon.N("firepower"))
			g.HP = max(1, demon.N("armour"))
			g.MaxHP = g.HP
			g.Level = 1
			enemy.Giants = append(enemy.Giants, g)
			enemy.Attack += g.Attack
			enemy.HP += g.HP
		}
		state(r)["godhood:attempt"]++
		if err := e.companionTeam(r, &own); err != nil {
			return nil, err
		}
		result, err := battle.Run(e.Config, own, enemy, r.ID^id^state(r)["godhood:attempt"])
		if err != nil {
			return nil, err
		}
		if result.Win {
			r.Set(Key(48022, id), cleared+1)
		}
		r.Set(Key(47022, id), stage)
		return result, nil
	default:
		return nil, Deny("unknown godhood operation")
	}
	r.Set(Key(47022, id), stage)
	return map[string]any{}, nil
}
