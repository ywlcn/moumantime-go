package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) MonsterDaily(r *storage.Role) {
	day := (e.Sec()+28800)/86400 + 1
	if Get(r, 2077) == day {
		return
	}
	if Get(r, 2077) > 0 {
		state(r)["monster:previous-day"] = Get(r, 2077)
		state(r)["monster:previous-damage"] = Get(r, 3077)
	}
	r.Set(2077, day)
	r.Set(1077, 0)
	r.Set(3077, 0)
	r.Set(7077, 0)
}

func (e *Engine) monsterRankValue(r *storage.Role, tid int64) int64 {
	day := (e.Sec()+28800)/86400 + 1
	current := int64(109)
	if day%2 == 1 {
		current = 107
	}
	wanted := day
	if tid != current {
		wanted--
	}
	if Get(r, 2077) == wanted {
		return Get(r, 3077)
	}
	if r.State["monster:previous-day"] == wanted {
		return r.State["monster:previous-damage"]
	}
	return 0
}

func (e *Engine) MonsterFight(r *storage.Role, tid int64) (any, error) {
	e.MonsterDaily(r)
	row := e.Config.Get("Monster", tid)
	if row == nil || Get(r, Key(2004, 2001)) == 0 {
		return nil, Deny("monster locked")
	}
	day := (e.Sec()+28800)/86400 + 1
	weekday := (day+2)%7 + 1
	active := false
	for _, raw := range row.A("days") {
		if gameconfig.Number(raw) == weekday {
			active = true
		}
	}
	if !active || (e.Sec()+28800)%86400 >= e.Config.Constants.N("MONSTER_FIGHT_END_TIME") || Get(r, 1077) >= e.Config.Constants.N("MONSTER_COUNT") {
		return nil, Deny("monster fight unavailable")
	}
	stages := []gameconfig.Row{}
	var hp int64
	for _, stage := range e.Config.Tables["FightBossDamage"] {
		if stage.N("boss") == row.N("boss") {
			stages = append(stages, stage)
			hp += stage.N("hp")
		}
	}
	if len(stages) == 0 || hp < 2 || hp > 1e15 {
		return nil, Deny("monster stages unavailable")
	}
	name, _ := r.Attributes["7001"].(string)
	own := battle.Team{RoleID: r.ID, Name: name, Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 {
			return nil, Deny("giant not owned")
		}
		if err := e.Require(r, slot["need_con"], 0); err != nil {
			return nil, err
		}
		g, err := e.combatGiant(r, id, slot.N("tid"))
		if err != nil {
			return nil, err
		}
		if e.Config.Get("Giant", id).N("soldier_type") == row.N("effect_arg") {
			g.Attack = g.Attack * (1000 + row.N("effect_value")) / 1000
			g.HP = g.HP * (1000 + row.N("effect_value")) / 1000
			g.MaxHP = g.HP
		}
		own.Giants = append(own.Giants, g)
		own.HP += g.HP
		own.Attack += g.Attack
	}
	if len(own.Giants) == 0 {
		return nil, Deny("deploy giants first")
	}
	if err := e.companionTeam(r, &own); err != nil {
		return nil, err
	}
	// Last configured bar is a terminal buffer: stop one HP before exhausting
	// the finite client HUD array. The local simulator retains the 50-round cap.
	enemy := battle.Team{BossTid: row.N("boss"), Giants: []battle.Giant{}, HP: hp - 1, Attack: stages[0].N("attack")}
	result, err := battle.Run(e.Config, own, enemy, r.ID^e.Sec()^Get(r, 5077))
	if err != nil {
		return nil, err
	}
	a := NewAward()
	left := result.Damage
	late := (e.Sec()+28800)/86400-(Get(r, 3061)+28800)/86400+1 > e.Config.Constants.N("MONSTER_AWARD_OPEN_DAY_THRESHOLD")
	for _, stage := range stages {
		if left < stage.N("hp") {
			break
		}
		left -= stage.N("hp")
		pack := stage.N("packA")
		if late {
			pack = stage.N("packB")
		}
		if (!late && Get(r, Key(2004, 6124)) > 0) || (late && Get(r, Key(2004, 5103)) > 0) {
			if replacement := map[int64]int64{241043: 241052, 241044: 241053, 241045: 241054, 241046: 241055}[pack]; replacement != 0 {
				pack = replacement
			}
		}
		if err = e.DrawPack(r, a, pack, 0); err != nil {
			return nil, err
		}
	}
	r.Set(1077, Get(r, 1077)+1)
	r.Set(5077, Get(r, 5077)+1)
	r.Set(3077, Get(r, 3077)+result.Damage)
	r.Set(7077, Get(r, 7077)+result.Damage)
	if result.Damage > Get(r, Key(6077, tid)) {
		r.Set(Key(6077, tid), result.Damage)
		r.Set(Key(8077, tid), true)
	}
	if err := e.astrologyTaskEvent(r, 344, 1); err != nil {
		return nil, err
	}
	return map[string]any{"result": result, "award": a}, nil
}

func (e *Engine) MonsterRankAward(r *storage.Role, roles []*storage.Role) (any, error) {
	day := (e.Sec()+28800)/86400 + 1
	if Get(r, Key(2004, 2001)) == 0 || Get(r, 4077) >= day {
		return nil, Deny("monster rank reward unavailable")
	}
	tid := int64(107)
	if day%2 == 1 {
		tid = 109
	}
	rank, err := e.RoleRank(r, roles, tid, 100)
	if err != nil {
		return nil, err
	}
	if rank.MyRank <= 0 {
		return nil, Deny("no previous monster rank")
	}
	return e.monsterRankAwardAt(r, rank.MyRank)
}

func (e *Engine) monsterRankAwardAt(r *storage.Role, rank int64) (any, error) {
	day := (e.Sec()+28800)/86400 + 1
	for _, row := range e.Config.Tables["MonsterReward"] {
		if rank <= row.N("rank") {
			a := NewAward()
			if err := e.grantLists(r, a, row.A("awards"), row.A("counts")); err != nil {
				return nil, err
			}
			r.Set(4077, day)
			return a, nil
		}
	}
	return nil, Deny("monster rank outside reward range")
}

// MonsterRewardScope validates the original rank configuration and returns the
// stable day/score used by the authoritative indexed predecessor query.
func (e *Engine) MonsterRewardScope(r *storage.Role) (day, score int64, err error) {
	day = (e.Sec()+28800)/86400 + 1
	if Get(r, Key(2004, 2001)) == 0 || Get(r, 4077) >= day {
		return 0, 0, Deny("monster rank reward unavailable")
	}
	tid := int64(107)
	if day%2 == 1 {
		tid = 109
	}
	if row := e.Config.Get("Rank", tid); row != nil && row.N("init_attr") != 0 {
		return 0, 0, Deny("monster rank source unavailable")
	}
	rank, err := e.RoleRank(r, []*storage.Role{r}, tid, 100)
	if err != nil {
		return 0, 0, err
	}
	if rank.MyRank <= 0 {
		return 0, 0, Deny("no previous monster rank")
	}
	return day - 1, rank.MyValue, nil
}

func (e *Engine) MonsterRankAwardIndexed(r *storage.Role, day, score, ahead int64) (any, error) {
	currentDay, currentScore, err := e.MonsterRewardScope(r)
	if err != nil {
		return nil, err
	}
	if day != currentDay || score != currentScore || ahead < 0 {
		return nil, Deny("monster rank changed; retry")
	}
	return e.monsterRankAwardAt(r, ahead+1)
}
