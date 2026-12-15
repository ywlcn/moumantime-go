package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Build only from selected, owned members. The local suppression policy caps
// each giant's level contribution linearly at the configured difficulty limit.
func (e *Engine) teamPveOwnCombat(team *teamPveRecord, roles map[string]*storage.Role) (battle.Team, error) {
	out := battle.Team{Bonuses: map[int64]int64{}, EnemyBonuses: map[int64]int64{}}
	f := team.Team.FightTeam
	if f == nil {
		return out, Deny("choose actual team formation first")
	}
	capLv := e.Config.Get("TeamPveDifficulty", team.Team.Difficulty).N("level_limit")
	for i, selected := range f.GiantList {
		if selected.PlayerID == 0 {
			continue
		}
		owner := roles[team.Accounts[selected.PlayerID]]
		if owner == nil || owner.ID != selected.PlayerID || Get(owner, Key(1022, selected.Tid)) == 0 {
			return out, Deny("selected giant owner unavailable")
		}
		giant, err := e.combatGiant(owner, selected.Tid, int64(i+1))
		if err != nil {
			return out, err
		}
		level := max(int64(1), Get(owner, Key(2022, selected.Tid)))
		if capLv > 0 && level > capLv {
			giant.Attack = max(1, giant.Attack*capLv/level)
			giant.HP = max(1, giant.HP*capLv/level)
			giant.MaxHP = giant.HP
		}
		out.Giants = append(out.Giants, giant)
		out.Attack += giant.Attack
		out.HP += giant.HP
		out.Bonuses[126] += max(0, Get(owner, Key(86099, selected.Tid)))
		out.Bonuses[127] += max(0, Get(owner, Key(87099, selected.Tid)))
	}
	if len(out.Giants) == 0 {
		return out, Deny("deploy owned giants first")
	}
	// Team firepower/armour uses the mean of its actual selected giants.
	out.Bonuses[126] /= int64(len(out.Giants))
	out.Bonuses[127] /= int64(len(out.Giants))
	for _, pet := range f.PetList {
		if pet.PetTid == 0 {
			continue
		}
		owner := roles[team.Accounts[pet.PlayerID]]
		if owner == nil || owner.ID != pet.PlayerID || Get(owner, Key(1071, pet.PetTid)) == 0 {
			return out, Deny("selected pet owner unavailable")
		}
		if e.Config.Get("Pet", pet.PetTid).B("holy") {
			if err := e.teamPveHolyCombat(owner, pet.PetTid, &out); err != nil {
				return out, err
			}
			continue
		}
		evolved := e.petEvolve(pet.PetTid, Get(owner, Key(33071, pet.PetTid)))
		if evolved == nil {
			return out, Deny("pet evolution unavailable")
		}
		lv := int64(0)
		threshold := int64(-1)
		for _, row := range e.Config.Tables["PetFightSkillLv"] {
			if row.N("tid") <= Get(owner, Key(3071, pet.PetTid)) && row.N("tid") > threshold {
				threshold = row.N("tid")
				lv = row.N("fight_lv")
			}
		}
		if lv < 1 {
			return out, Deny("pet fight skill level unavailable")
		}
		out.Pets = append(out.Pets, evolved.N("tid"))
		out.Skills = append(out.Skills, battle.ExtraSkill{Tid: evolved.N("fight_skill"), Level: lv})
		if evolved.N("evolve_skill") > 0 {
			out.Skills = append(out.Skills, battle.ExtraSkill{Tid: evolved.N("evolve_skill"), Level: evolved.N("evolve_skill_lv")})
		}
	}
	for _, ploy := range f.PloyList {
		if ploy.PloyTid == 0 {
			continue
		}
		owner := roles[team.Accounts[ploy.PlayerID]]
		if owner == nil || owner.ID != ploy.PlayerID {
			return out, Deny("selected strategy owner unavailable")
		}
		inventory, err := ployRead(owner)
		if err != nil {
			return out, err
		}
		if inventory[ploy.PloyTid][ploy.Level] <= 0 {
			return out, Deny("selected strategy level no longer owned")
		}
		if e.ployMythType(ploy.PloyTid) == 1 {
			if err := e.teamPveMythCombat(owner, ploy.PloyTid, ploy.Level, &out); err != nil {
				return out, err
			}
			continue
		}
		for _, raw := range e.Config.Get("Ploy", ploy.PloyTid).A("fight_skill") {
			out.Skills = append(out.Skills, battle.ExtraSkill{Tid: gameconfig.Number(raw), Level: ploy.Level, Passive: true})
		}
	}
	if f.CarTid > 0 {
		owner := roles[team.Accounts[team.Team.Captain]]
		if owner == nil || Get(owner, 2098) != f.CarTid || Get(owner, Key(1098, f.CarTid)) == 0 {
			return out, Deny("captain car unavailable")
		}
		row := e.carLevel(owner)
		if row == nil {
			return out, Deny("captain car skill unavailable")
		}
		out.CarTid = f.CarTid
		out.Skills = append(out.Skills, battle.ExtraSkill{Tid: row.N("fight_skill"), Level: row.N("fight_skill_lv"), Passive: true})
	}
	out.MaxHP = out.HP
	return out, nil
}
func (e *Engine) teamPveEnemyCombat(row gameconfig.Row) (battle.Team, error) {
	out := battle.Team{Bonuses: map[int64]int64{103: row.N("dmg_add"), 104: row.N("dmg_dec"), 126: row.N("firepower"), 127: row.N("armour")}}
	ids := row.A("giant_effect_list")
	if len(ids) == 0 || len(ids) > 25 || row.N("hp") <= 0 || row.N("attack") <= 0 {
		return out, Deny("team pve enemy configuration unavailable")
	}
	for i, raw := range ids {
		ef := e.Config.Get("GiantEffect", gameconfig.Number(raw))
		if ef == nil {
			return out, Deny("enemy giant effect missing")
		}
		robot := &storage.Role{Attributes: map[string]any{}}
		robot.Set(Key(27022, ef.N("giant")), ef.N("tid"))
		g, err := e.combatGiant(robot, ef.N("giant"), int64(i+1))
		if err != nil {
			return out, err
		}
		g.Attack = row.N("attack") / int64(len(ids))
		g.HP = row.N("hp") / int64(len(ids))
		if i == 0 {
			g.Attack += row.N("attack") % int64(len(ids))
			g.HP += row.N("hp") % int64(len(ids))
		}
		g.MaxHP = g.HP
		out.Giants = append(out.Giants, g)
		out.Attack += g.Attack
		out.HP += g.HP
	}
	for i, raw := range row.A("pets") {
		lv := int64(0)
		if i < len(row.A("pet_evolve_lvs")) {
			lv = gameconfig.Number(row.A("pet_evolve_lvs")[i])
		}
		pet := e.petEvolve(gameconfig.Number(raw), lv)
		if pet == nil {
			return out, Deny("enemy pet evolution missing")
		}
		out.Pets = append(out.Pets, pet.N("tid"))
		out.Skills = append(out.Skills, battle.ExtraSkill{Tid: pet.N("fight_skill"), Level: 1})
		if pet.N("evolve_skill") > 0 {
			out.Skills = append(out.Skills, battle.ExtraSkill{Tid: pet.N("evolve_skill"), Level: pet.N("evolve_skill_lv")})
		}
	}
	for _, raw := range row.A("ploys") {
		for _, id := range e.Config.Get("Ploy", gameconfig.Number(raw)).A("fight_skill") {
			out.Skills = append(out.Skills, battle.ExtraSkill{Tid: gameconfig.Number(id), Level: 1, Passive: true})
		}
	}
	for i, raw := range row.A("fight_skills") {
		if i >= len(row.A("fight_skill_lvs")) {
			return out, Deny("enemy extra skill level missing")
		}
		out.Skills = append(out.Skills, battle.ExtraSkill{Tid: gameconfig.Number(raw), Level: gameconfig.Number(row.A("fight_skill_lvs")[i]), Passive: true})
	}
	for i, raw := range row.A("fight_attrs") {
		if i >= len(row.A("fight_attrs_value")) {
			return out, Deny("enemy attribute value missing")
		}
		out.Bonuses[gameconfig.Number(raw)] = gameconfig.Number(row.A("fight_attrs_value")[i])
	}
	if row.N("robot_car_tid") > 0 {
		out.CarTid = row.N("robot_car_tid")
		var chosen gameconfig.Row
		for _, car := range e.Config.Tables["CarStarLevel"] {
			if car.N("fight_skill_lv") == row.N("car_skill_lv") && (chosen == nil || car.N("tid") < chosen.N("tid")) {
				chosen = car
			}
		}
		if chosen == nil {
			return out, Deny("enemy car skill missing")
		}
		out.Skills = append(out.Skills, battle.ExtraSkill{Tid: chosen.N("fight_skill"), Level: chosen.N("fight_skill_lv"), Passive: true})
	}
	// Local mixed-boss rule: retain the real army, aggregate the configured
	// boss life segments into the same health pool, and alternate army/boss
	// skills in battle. This does not claim native resurrection animation.
	if bossID := e.Config.Get("TeamPveBoss", row.N("boss")).N("boss"); bossID > 0 {
		boss := e.Config.Get("FightBoss", bossID)
		if boss == nil {
			return out, Deny("mixed boss configuration missing")
		}
		stages := []gameconfig.Row{}
		for _, stage := range e.Config.Tables["FightBossDamage"] {
			if stage.N("boss") == bossID {
				stages = append(stages, stage)
			}
		}
		sort.Slice(stages, func(i, j int) bool { return stages[i].N("tid") < stages[j].N("tid") })
		lives := boss.N("revive_count") + 1
		if lives < 1 || lives > 1000 || len(stages) == 0 {
			return out, Deny("mixed boss life configuration missing")
		}
		for life := int64(0); life < lives; life++ {
			// Configured TeamPve bosses with nine revives have one HP row;
			// reuse that last row for subsequent lives in the local aggregate.
			stage := stages[min(int(life), len(stages)-1)]
			if stage.N("hp") <= 0 || stage.N("hp") > 1e15-out.HP {
				return out, Deny("mixed boss life out of range")
			}
			out.HP += stage.N("hp")
		}
		if stages[0].N("attack") <= 0 || stages[0].N("attack") > 1e15-out.Attack {
			return out, Deny("mixed boss attack out of range")
		}
		out.Attack += stages[0].N("attack")
		out.BossTid = bossID
		for i, raw := range boss.A("skill_list_boss_live_only") {
			levels := boss.A("skill_lv_list_boss_live_only")
			if i >= len(levels) {
				return out, Deny("mixed boss live skill level missing")
			}
			out.Skills = append(out.Skills, battle.ExtraSkill{Tid: gameconfig.Number(raw), Level: gameconfig.Number(levels[i]), Passive: true})
		}
	}
	out.MaxHP = out.HP
	return out, nil
}
