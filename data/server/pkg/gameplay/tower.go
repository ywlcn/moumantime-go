package gameplay

import (
	"crypto/rand"
	"math/big"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) TowerDaily(r *storage.Role) {
	if Get(r, Key(2004, 980)) == 0 {
		return
	}
	if (Get(r, 4073)+28800)/86400 == (e.Sec()+28800)/86400 {
		return
	}
	for _, key := range []int64{1073, 3073, 7073, 10073, 11073, 12073, 13073, 14073, 15073} {
		r.Set(key, 0)
	}
	for _, p := range e.Config.Tables["TowerPack"] {
		r.Set(Key(6073, p.N("tid")), 0)
	}
	for i := int64(0); i < 3; i++ {
		r.Set(Key(5073, i), 0)
	}
	r.Set(4073, e.Sec())
}

// Configured power supplies a local robot model where exact official statistics are absent.
func (e *Engine) towerTeams(r *storage.Role, row gameconfig.Row, soldierType int64, talents bool) (battle.Team, battle.Team, error) {
	own := battle.Team{Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
	enemy := battle.Team{}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if soldierType > 0 {
			break
		}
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
	}
	if soldierType > 0 {
		// Rift uses the owned giants of the selected soldier type.
		for _, row := range e.Config.Tables["Giant"] {
			if row.N("soldier_type") != soldierType || Get(r, Key(1022, row.N("tid"))) == 0 {
				continue
			}
			g, err := e.combatGiant(r, row.N("tid"), int64(len(own.Giants)+1))
			if err != nil {
				return own, enemy, err
			}
			own.Giants = append(own.Giants, g)
		}
	}
	if len(own.Giants) == 0 {
		return own, enemy, Deny("deploy giants first")
	}
	for i, raw := range row.A("giant_effect_list") {
		ef := e.Config.Get("GiantEffect", gameconfig.Number(raw))
		robot := &storage.Role{Attributes: map[string]any{}}
		robot.Set(Key(27022, ef.N("giant")), ef.N("tid"))
		g, err := e.combatGiant(robot, ef.N("giant"), int64(i+1))
		if err != nil {
			return own, enemy, err
		}
		g.Attack = max(1, row.N("power")/int64(len(row.A("giant_effect_list")))/11)
		g.HP = g.Attack * 10
		enemy.Giants = append(enemy.Giants, g)
	}
	if len(enemy.Giants) == 0 {
		return own, enemy, Deny("missing tower opponent")
	}
	for side, team := range []*battle.Team{&own, &enemy} {
		for i := range team.Giants {
			g := &team.Giants[i]
			kind := e.Config.Get("Giant", g.Tid).N("soldier_type")
			atk, hp, dec := int64(0), int64(0), int64(0)
			for _, p := range e.Config.Tables["TowerPack"] {
				if !talents {
					break
				}
				lv := Get(r, Key(6073, p.N("tid")))
				if lv == 0 {
					continue
				}
				s := e.Config.Get("Skill", p.N("skill"))
				if s.N("effect_arg") != kind {
					continue
				}
				v, err := e.SkillValue(s.N("tid"), lv)
				if err != nil {
					return own, enemy, err
				}
				switch e.Config.Get("Effect", s.N("effect")).N("prop") {
				case 801:
					atk += v
				case 802:
					hp += v
				case 803:
					dec += v
				}
			}
			if side == 0 {
				g.Attack = g.Attack * (1000 + atk) / 1000
				g.HP = g.HP * (1000 + hp) / 1000
			} else {
				g.Attack = max(1, g.Attack*max(0, 1000-dec)/1000)
			}
			g.MaxHP = g.HP
			g.Power = g.Attack + g.HP
			team.Attack += g.Attack
			team.HP += g.HP
		}
	}
	if err := e.companionTeam(r, &own); err != nil {
		return own, enemy, err
	}
	return own, enemy, nil
}

func (e *Engine) towerChoices(r *storage.Role) error {
	for i := int64(0); i < 3; i++ {
		r.Set(Key(5073, i), 0)
	}
	per := e.Config.Constants.N("PACK_PER_MISSION")
	if per <= 0 || Get(r, 1073)/per <= Get(r, 7073)/per {
		return nil
	}
	pool := []gameconfig.Row{}
	for _, p := range e.Config.Tables["TowerPack"] {
		if Get(r, Key(6073, p.N("tid"))) < p.N("max") && p.N("rate") > 0 {
			pool = append(pool, p)
		}
	}
	for i := int64(0); i < 3 && len(pool) > 0; i++ {
		var total int64
		for _, p := range pool {
			total += p.N("rate")
		}
		roll, err := rand.Int(rand.Reader, big.NewInt(total))
		if err != nil {
			return err
		}
		v := roll.Int64()
		for j, p := range pool {
			v -= p.N("rate")
			if v < 0 {
				r.Set(Key(5073, i), p.N("tid"))
				pool = append(pool[:j], pool[j+1:]...)
				break
			}
		}
	}
	return nil
}

func (e *Engine) TowerFight(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 980)) == 0 {
		return nil, Deny("tower locked")
	}
	e.TowerDaily(r)
	id := Get(r, 1073) + 1
	row := e.Config.Get("TowerMission", id)
	if row == nil {
		return nil, Deny("tower completed")
	}
	own, enemy, err := e.towerTeams(r, row, 0, true)
	if err != nil {
		return nil, err
	}
	state(r)["tower:attempt"]++
	result, err := battle.Run(e.Config, own, enemy, r.ID^id^state(r)["tower:attempt"])
	if err != nil {
		return nil, err
	}
	r.Set(10073, Get(r, 10073)+1)
	a := NewAward()
	if result.Win {
		first := id > Get(r, 2073)
		r.Set(1073, id)
		r.Set(2073, max(Get(r, 2073), id))
		if first {
			if err = e.grantLists(r, a, row.A("base_award"), row.A("base_award_count")); err != nil {
				return nil, err
			}
		}
		if err = e.grantLists(r, a, row.A("award"), row.A("award_count")); err != nil {
			return nil, err
		}
		if Get(r, Key(5073, 0)) == 0 {
			if err = e.towerChoices(r); err != nil {
				return nil, err
			}
		}
	}
	return map[string]any{"isWin": result.Win, "result": result, "award": a}, nil
}

func (e *Engine) TowerSelect(r *storage.Role, id int64) error {
	if Get(r, Key(2004, 980)) == 0 {
		return Deny("tower locked")
	}
	e.TowerDaily(r)
	if id == 0 {
		if Get(r, 8073) == 0 || Get(r, Key(2004, 983)) == 0 {
			return Deny("automatic selection locked")
		}
		id = Get(r, Key(5073, 0))
		for i := int64(0); i < int64(len(e.Config.Tables["TowerPack"])); i++ {
			p := Get(r, Key(9073, i))
			found := false
			for j := int64(0); j < 3; j++ {
				if p > 0 && p == Get(r, Key(5073, j)) {
					id = p
					found = true
					break
				}
			}
			if found {
				break
			}
		}
	}
	valid := false
	for i := int64(0); i < 3; i++ {
		if id > 0 && Get(r, Key(5073, i)) == id {
			valid = true
		}
	}
	p := e.Config.Get("TowerPack", id)
	per := e.Config.Constants.N("PACK_PER_MISSION")
	if !valid || p == nil || per <= 0 || Get(r, 1073)/per <= Get(r, 7073)/per || Get(r, Key(6073, id)) >= p.N("max") {
		return Deny("invalid tower talent selection")
	}
	r.Set(Key(6073, id), Get(r, Key(6073, id))+1)
	r.Set(7073, (Get(r, 7073)/per+1)*per)
	return e.towerChoices(r)
}

func (e *Engine) TowerScan(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 981)) == 0 {
		return nil, Deny("tower scan locked")
	}
	e.TowerDaily(r)
	target := Get(r, 2073) - e.Config.Constants.N("TOWER_SCAN_REDUCE")
	if Get(r, 3073) > 0 || target <= Get(r, 1073) {
		return nil, Deny("tower scan unavailable")
	}
	var reward gameconfig.Row
	for _, v := range e.Config.Tables["TowerScan"] {
		if v.N("tid") <= Get(r, 2073) && (reward == nil || v.N("tid") > reward.N("tid")) {
			reward = v
		}
	}
	if reward == nil {
		return nil, Deny("tower scan reward unavailable")
	}
	a := NewAward()
	if err := e.grantLists(r, a, reward.A("award"), reward.A("award_count")); err != nil {
		return nil, err
	}
	r.Set(1073, target)
	r.Set(3073, target)
	return a, e.towerChoices(r)
}
