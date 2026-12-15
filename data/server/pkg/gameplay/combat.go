package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) giantEffect(r *storage.Role, id int64) gameconfig.Row {
	rows, indexed := e.Config.GiantEffects(id)
	if !indexed {
		for _, v := range e.Config.Tables["GiantEffect"] {
			if v.N("giant") == id {
				rows = append(rows, v)
			}
		}
	}
	var chosen gameconfig.Row
	want := Get(r, Key(27022, id))
	for _, v := range rows {
		if chosen == nil || v.N("tid") == want {
			chosen = v
		}
	}
	return chosen
}
func (e *Engine) combatGiant(r *storage.Role, id, slot int64) (battle.Giant, error) {
	return e.combatGiantDepth(r, id, slot, 0)
}
func (e *Engine) combatGiantDepth(r *storage.Role, id, slot int64, depth int) (battle.Giant, error) {
	return e.combatGiantDepthMode(r, id, slot, depth, true)
}
func (e *Engine) combatGiantDepthMode(r *storage.Role, id, slot int64, depth int, inherit bool) (battle.Giant, error) {
	if depth > 8 {
		return battle.Giant{}, Deny("equipment inheritance cycle")
	}
	row := e.giantEffect(r, id)
	if row == nil {
		return battle.Giant{}, Deny("unknown giant effect")
	}
	values := [2]int64{}
	soldier := int64(0)
	if giant := e.Config.Get("Giant", id); giant != nil {
		soldier = giant.N("soldier_type")
	}
	for i := 0; i < 2; i++ {
		if len(row.A("lvUp_add")) < 2 || len(row.A("breakThough_add")) < 2 || len(row.A("lv_attr_correct")) < 2 {
			return battle.Giant{}, Deny("invalid giant curve")
		}
		a, err := e.CurveValue(gameconfig.Number(row.A("lvUp_add")[i]), max(1, Get(r, Key(2022, id))))
		if err != nil {
			return battle.Giant{}, err
		}
		b, err := e.CurveValue(gameconfig.Number(row.A("breakThough_add")[i]), Get(r, Key(3022, id)))
		if err != nil {
			return battle.Giant{}, err
		}
		var starRate int64
		for j, raw := range row.A("star_skills") {
			if j >= len(row.A("star_skill_lvs")) {
				return battle.Giant{}, Deny("missing star skill curve")
			}
			skill := e.Config.Get("Skill", gameconfig.Number(raw))
			prop, _ := e.effectStat(skill.N("effect"))
			if prop == int64(104+i) {
				level := e.levelByTotal(gameconfig.Number(row.A("star_skill_lvs")[j]), Get(r, Key(8022, id)))
				v, err := e.SkillValue(skill.N("tid"), level)
				if err != nil {
					return battle.Giant{}, err
				}
				starRate += v
			}
		}
		flat, rate, err := e.giantDevelopmentBonus(r, id, i)
		if err != nil {
			return battle.Giant{}, err
		}
		extraBase := Get(r, Key(10022+int64(i)*1000, id))
		if err := e.companionEffects(r, func(effect, arg, v int64) error {
			prop, code := e.effectStat(effect)
			if prop != int64(102+i) {
				return nil
			}
			if code == 111 || (code == 2 && arg == id) || (code == 114 && arg == soldier) {
				extraBase += v
			}
			return nil
		}); err != nil {
			return battle.Giant{}, err
		}
		value := ((float64(a)+float64(b))*float64(gameconfig.Number(row.A("lv_attr_correct")[i]))/1000+float64(extraBase))*(1+float64(starRate+rate)/1000) + float64(flat)
		if value < 0 || value > 1e14 {
			return battle.Giant{}, Deny("giant statistics exceed limit")
		}
		values[i] = max(1, int64(math.Ceil(value)))
	}
	skin := int64(0)
	index, totalSkinLv := int64(0), int64(0)
	for _, v := range e.Config.GiantSkins(id) {
		if skin == 0 || index == Get(r, Key(19022, id)) {
			skin = v.N("tid")
		}
		totalSkinLv += Get(r, Key(18022, v.N("tid")))
		index++
	}
	if linked := Get(r, Key(22022, id)); inherit && linked != 0 && Get(r, Key(21022, id)) > 0 {
		other, err := e.combatGiantDepth(r, linked, 1, depth+1)
		if err != nil {
			return battle.Giant{}, err
		}
		for _, raw := range e.Config.Get("GiantEquip", id).A("skills") {
			s := e.Config.Get("Skill", gameconfig.Number(raw))
			p := e.Config.Get("Effect", s.N("effect")).N("prop")
			v, err := e.SkillValue(s.N("tid"), Get(r, Key(21022, id)))
			if err != nil {
				return battle.Giant{}, err
			}
			if p == 117 {
				values[0] += int64(math.Ceil(float64(other.Attack) * float64(v) / 1000))
			}
			if p == 118 {
				values[1] += int64(math.Ceil(float64(other.HP) * float64(v) / 1000))
			}
		}
	}
	if inherit {
		atk, hp, err := e.astrologyInherit(r, id)
		if err != nil {
			return battle.Giant{}, err
		}
		values[0] += atk
		values[1] += hp
	}
	skill, pre := row.N("fight_skill"), row.N("pre_fight_skill")
	for _, s := range e.Config.GiantSkinEffects(id) {
		if s.N("giant_effect") == row.N("tid") && s.N("skin_total_lv") <= totalSkinLv {
			skill = s.N("fight_skill")
			if s.N("pre_fight_skill") > 0 {
				pre = s.N("pre_fight_skill")
			}
		}
	}
	divinity := int64(0)
	if god := e.Config.Get("GiantGodhood", id); god != nil {
		for i, raw := range god.A("stage_effect") {
			if gameconfig.Number(raw) == 1632 && i < len(god.A("stage_effect_value")) {
				divinity, _ = e.CurveValue(gameconfig.Number(god.A("stage_effect_value")[i]), Get(r, Key(47022, id)))
			}
		}
	}
	return battle.Giant{Tid: id, Slot: slot, Skin: skin, PreSkill: pre, Skill: skill, Divinity: divinity, Level: max(1, e.Config.Get("GiantStar", Get(r, Key(8022, id))).N("fight_skill_lv")), Attack: values[0], HP: values[1], MaxHP: values[1], Power: values[0] + values[1]}, nil
}

// Client getMissionInfo treats exact hundreds as the previous chapter.
func MissionFinishedChapter(r *storage.Role) int64 {
	mission := Get(r, 1030)
	if mission <= 0 {
		return 0
	}
	chapter := mission / 100
	if mission%100 == 0 {
		chapter--
	}
	return chapter - 1
}

func (e *Engine) CombatDerived(r *storage.Role) error {
	if Get(r, Key(2004, 10)) > 0 && Get(r, 1030) == 0 {
		r.Set(1030, 101)
	}
	chapter := MissionFinishedChapter(r)
	chapterChanged := Get(r, 13030) != chapter
	if chapterChanged {
		r.Set(13030, chapter)
	}
	// Giant attack and camp caps do not follow the resource clock. A wallet
	// tick keeps the previous stats; a level, equip or tech change clears them.
	fresh := derivedFresh(r)
	// Team-slot unlocks only move when mission progress or combat inputs change.
	// Scanning every GiantTeam row on each settle burned CPU for no attribute writes.
	if !fresh || chapterChanged {
		for _, slot := range e.Config.Tables["GiantTeam"] {
			if slot.N("type") == 0 {
				ok, err := e.Check(r, slot["need_con"], 0)
				r.Set(Key(7024, slot.N("tid")), err == nil && ok)
			}
		}
	}
	if fresh {
		return nil
	}
	r.DerivedStamp = 0
	var power int64
	for _, row := range e.Config.Tables["Giant"] {
		id := row.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		if e.Config.Get("GiantGodhood", id) != nil && Get(r, Key(47022, id)) == 0 {
			r.Set(Key(47022, id), 1)
		}
		g, err := e.combatGiant(r, id, 1)
		if err != nil {
			return err
		}
		r.Set(Key(4099, id), g.Attack)
		r.Set(Key(5099, id), g.HP)
		r.Set(Key(52099, id), g.Power)
		r.Set(Key(93099, id), g.Divinity)
		power += g.Power
	}
	r.Set(49099, power)
	var soldiers, wounded int64
	type camp struct{ tid, kind int64 }
	var camps []camp
	counted := map[int64]bool{}
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") != 4 || Get(r, Key(3020, b.N("tid"))) == 0 {
			continue
		}
		kind := b.N("arm")
		id := Get(r, Key(2021, kind))
		if id == 0 {
			list := e.Config.Get("SoldierType", kind).A("soldier_list")
			if len(list) == 0 {
				continue
			}
			id = gameconfig.Number(list[0])
			r.Set(Key(2021, kind), id)
		}
		s := e.Config.Get("Soldier", id)
		// Barracks upgrades read this level. The soldier id alone is not enough.
		r.Set(Key(4021, kind), id%100)
		r.Set(Key(35099, kind), s.N("dmg"))
		r.Set(Key(36099, kind), s.N("hp"))
		// One arm is one headcount. A second era's barracks must not count it again,
		// or free population (24002) shrinks by the whole army every new age.
		if !counted[kind] {
			counted[kind] = true
			soldiers += Get(r, Key(1021, kind))
			wounded += Get(r, Key(14021, kind))
		}
		camps = append(camps, camp{b.N("tid"), kind})
	}
	armCap := map[int64]int64{}
	for _, c := range camps {
		// Client addLvEffect stacks Effect 4017 from every unlocked barracks of the
		// arm, then copies that total onto each camp. A new era's barracks adds its
		// own beds; keeping only the larger camp makes the recruit batch miss.
		cap, ok := armCap[c.kind]
		if !ok {
			cap = e.campArmLimit(r, c.kind)
			armCap[c.kind] = cap
		}
		r.Set(Key(15021, c.kind), cap)
		r.Set(Key(13099, c.kind), cap)
		r.Set(Key(12020, c.tid), cap)
		// Client getBuildSummonCount keys 9021 by soldier type (arm), not build tid.
		r.Set(Key(9021, c.kind), Get(r, Key(1021, c.kind)))
	}
	r.Set(23002, soldiers)
	r.Set(5021, soldiers)
	r.Set(12021, wounded)
	return nil
}
func (e *Engine) campBase(r *storage.Role, id int64) int64 {
	row := e.BuildLevel(id, Get(r, Key(2020, id)))
	if row == nil {
		return 0
	}
	values := row.A("lv_value")
	if len(values) == 0 {
		return 0
	}
	return max(0, gameconfig.Number(values[0]))
}

func (e *Engine) campLimit(r *storage.Role, id int64) int64 {
	cap := e.campBase(r, id)
	b := e.Config.Get("Build", id)
	if b == nil {
		return cap
	}
	kind := b.N("arm")
	return cap + e.campGiantCapacity(r, kind) + e.campTechCapacity(r, kind)
}

// campTechCapacity is researched 屯兵 (4018 one arm, 4019 every arm), counted once per arm.
func (e *Engine) campTechCapacity(r *storage.Role, kind int64) int64 {
	var cap int64
	for _, tech := range e.Config.Tables["Tech"] {
		if Get(r, Key(1012, tech.N("tid"))) == 0 {
			continue
		}
		for _, raw := range tech.A("skills") {
			s := e.Config.Get("Skill", gameconfig.Number(raw))
			if s == nil {
				continue
			}
			switch s.N("effect") {
			case 4018:
				if s.N("effect_arg") != kind {
					continue
				}
			case 4019:
			default:
				continue
			}
			v, err := e.SkillValue(s.N("tid"), 1)
			if err != nil {
				continue
			}
			cap += max(0, v)
		}
	}
	return cap
}

// campArmLimit sums every unlocked barracks of the arm. The client does the same
// with Effect 4017, and giant/tech bonuses are shared rather than added per camp.
func (e *Engine) campArmLimit(r *storage.Role, kind int64) int64 {
	var base int64
	unlocked := false
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") != 4 || b.N("arm") != kind || Get(r, Key(3020, b.N("tid"))) == 0 {
			continue
		}
		unlocked = true
		base += e.campBase(r, b.N("tid"))
	}
	if !unlocked {
		return 0
	}
	return base + e.campGiantCapacity(r, kind) + e.campTechCapacity(r, kind)
}

// campGiantCapacity mirrors client PROP_GIANT_ARM → Effect 4018 (屯兵数量|兵种).
func (e *Engine) campGiantCapacity(r *storage.Role, kind int64) int64 {
	var bonus int64
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if g.N("soldier_type") != kind || Get(r, Key(1022, id)) == 0 {
			continue
		}
		if v := Get(r, Key(7099, id)); v > 0 {
			bonus += v
			continue
		}
		ef := e.giantEffect(r, id)
		if ef == nil {
			continue
		}
		soldiers, err := e.CurveValue(ef.N("soldier_add"), max(1, Get(r, Key(2022, id))))
		if err != nil {
			continue
		}
		if extra, err := e.schoolCapacity(r, id, 3); err == nil {
			soldiers += extra
		}
		bonus += max(0, soldiers)
	}
	return bonus
}
func (e *Engine) SetCombatTeam(r *storage.Role, slots, giants []int64) error {
	if len(slots) == 0 || len(slots) != len(giants) || len(slots) > 25 {
		return Deny("invalid team")
	}
	final := map[int64]int64{}
	for _, s := range e.Config.Tables["GiantTeam"] {
		if s.N("type") == 0 {
			final[s.N("tid")] = Get(r, Key(1024, s.N("tid")))
		}
	}
	seen := map[int64]bool{}
	for i, s := range slots {
		row := e.Config.Get("GiantTeam", s)
		if row == nil || row.N("type") != 0 || seen[s] {
			return Deny("invalid team slot")
		}
		seen[s] = true
		id := giants[i]
		if id < 0 || (id > 0 && (e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0)) {
			return Deny("giant not owned")
		}
		// One-key formation submits all 25 slots, with zero for locked slots.
		// Emptying a slot never requires unlocking it; placing a giant does.
		if id > 0 {
			if err := e.Require(r, row["need_con"], 0); err != nil {
				return err
			}
		}
		final[s] = id
	}
	seen = map[int64]bool{}
	for _, id := range final {
		if id == 0 {
			continue
		}
		if seen[id] {
			return Deny("duplicate team giant")
		}
		seen[id] = true
	}
	for slot, id := range final {
		r.Set(Key(1024, slot), id)
	}
	return nil
}
func (e *Engine) SummonSoldier(r *storage.Role, build, count int64) error {
	b := e.Config.Get("Build", build)
	if b == nil || b.N("type") != 4 || Get(r, Key(3020, build)) == 0 || count < 1 || count > 100000 {
		return Deny("invalid recruitment")
	}
	kind := b.N("arm")
	s := e.Config.Get("Soldier", Get(r, Key(2021, kind)))
	if s == nil || Get(r, Key(1021, kind))+count > e.campArmLimit(r, kind) || count > Get(r, 24002) {
		return Deny("recruitment capacity or population insufficient")
	}
	if err := spendScaled(r, s.A("cost_item"), s.A("cost_count"), count, 1000); err != nil {
		return err
	}
	r.Set(Key(1021, kind), Get(r, Key(1021, kind))+count)
	r.Set(8021, Get(r, 8021)+count)
	r.Set(Key(9021, kind), Get(r, Key(1021, kind)))
	return nil
}
func spendScaled(r *storage.Role, ids, counts []any, n, rate int64) error {
	if len(ids) != len(counts) || n < 0 || n > 1000000 || rate < 0 || rate > 1000 {
		return Deny("invalid cost")
	}
	for i, id := range ids {
		v := float64(gameconfig.Number(counts[i])) * float64(n) * float64(rate) / 1000
		if v < 0 || v > 9e15 {
			return Deny("cost overflow")
		}
		if err := Spend(r, gameconfig.Number(id), int64(math.Ceil(v))); err != nil {
			return err
		}
	}
	return nil
}

// healableCount is the largest prefix of want that the current stock can pay.
// A shortfall is not an error: one-key campaign heals what it can and keeps fighting.
func (e *Engine) healableCount(r *storage.Role, kind, want int64) int64 {
	s := e.Config.Get("Soldier", Get(r, Key(2021, kind)))
	if s == nil || want < 1 || want > 1000000 {
		return 0
	}
	ids, counts := s.A("cost_item"), s.A("cost_count")
	rate := s.N("heal_rate")
	if len(ids) != len(counts) || rate < 0 || rate > 1000 {
		return 0
	}
	n := want
	for i, raw := range ids {
		unit := float64(gameconfig.Number(counts[i])) * float64(rate) / 1000
		if unit <= 0 {
			continue
		}
		have := float64(Get(r, Key(13005, gameconfig.Number(raw))))
		m := int64(math.Floor(have / unit))
		if m < 0 {
			m = 0
		}
		for m < want && math.Ceil(unit*float64(m+1)) <= have {
			m++
		}
		for m > 0 && math.Ceil(unit*float64(m)) > have {
			m--
		}
		if m < n {
			n = m
		}
	}
	if n < 0 {
		return 0
	}
	return n
}
func (e *Engine) healAffordable(r *storage.Role) error {
	for _, kind := range e.Config.Tables["SoldierType"] {
		k := kind.N("tid")
		want := Get(r, Key(14021, k))
		n := e.healableCount(r, k, want)
		if n <= 0 {
			continue
		}
		if err := e.HealSoldiers(r, []int64{k}, []int64{n}); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) HealSoldiers(r *storage.Role, kinds, counts []int64) error {
	if len(kinds) == 0 || len(kinds) != len(counts) || len(kinds) > 4 {
		return Deny("invalid healing")
	}
	seen := map[int64]bool{}
	for i, k := range kinds {
		n := counts[i]
		s := e.Config.Get("Soldier", Get(r, Key(2021, k)))
		if seen[k] || s == nil || n < 1 || n > Get(r, Key(14021, k)) {
			return Deny("invalid wounded count")
		}
		seen[k] = true
		if err := spendScaled(r, s.A("cost_item"), s.A("cost_count"), n, s.N("heal_rate")); err != nil {
			return err
		}
		r.Set(Key(14021, k), Get(r, Key(14021, k))-n)
	}
	return nil
}

func (e *Engine) UpgradeSoldier(r *storage.Role, id int64) error {
	old, next := e.Config.Get("Soldier", id), e.Config.Get("Soldier", id+1)
	if old == nil || next == nil || old.N("type") != next.N("type") || Get(r, Key(2021, old.N("type"))) != id {
		return Deny("soldier is not current")
	}
	kind := old.N("type")
	count := Get(r, Key(1021, kind))
	// Wounded soldiers stay wounded. Promotion changes the tier, not the headcount,
	// so a camp does not have to be healed or filled first.
	if Get(r, Key(1012, next.N("lvUp_need_tech"))) == 0 || Get(r, Key(2020, next.N("build"))) < next.N("need_build_lv") || count < next.N("need_count") {
		return Deny("soldier upgrade requirements incomplete")
	}
	if err := spendScaled(r, next.A("lv_cost_item"), next.A("lv_cost_count"), count, 1000); err != nil {
		return err
	}
	r.Set(Key(2021, kind), id+1)
	r.Set(Key(4021, kind), (id+1)%100)
	return nil
}
func (e *Engine) MissionNormal(r *storage.Role, id int64, heal bool) (any, error) {
	row := e.Config.Get("MissionFight", id)
	if row == nil || Get(r, 1030) != id || Get(r, Key(2004, 10)) == 0 {
		return nil, Deny("mission is not current")
	}
	chapter := e.Config.Get("MissionChapter", id/100)
	// One-key sends isHeal. Heal whatever the stock can pay, then fight with whoever is healthy.
	// Failing the whole battle on a short heal bill is what made one-key stop after the first win.
	if heal {
		if err := e.healAffordable(r); err != nil {
			return nil, err
		}
	}
	own, enemy := []battle.Army{}, []battle.Army{}
	for _, kind := range e.Config.Tables["SoldierType"] {
		k := kind.N("tid")
		s := e.Config.Get("Soldier", Get(r, Key(2021, k)))
		if s == nil {
			continue
		}
		n := Get(r, Key(1021, k)) - Get(r, Key(14021, k))
		if n < 0 {
			n = 0
		}
		own = append(own, battle.Army{Type: k, Count: n, Power: float64(s.N("dmg")) * float64(s.N("hp")) / 1000, Restricts: kind.N("restrict_type"), RestrictRate: kind.N("restrict_rate")})
	}
	for i, raw := range chapter.A("soldier_list") {
		if i >= len(row.A("soldier_count_list")) {
			return nil, Deny("invalid mission army")
		}
		s := e.Config.Get("Soldier", gameconfig.Number(raw))
		kind := e.Config.Get("SoldierType", s.N("type"))
		enemy = append(enemy, battle.Army{Type: s.N("type"), Count: gameconfig.Number(row.A("soldier_count_list")[i]), Power: float64(s.N("dmg")) * float64(s.N("hp")) / 1000, Restricts: kind.N("restrict_type"), RestrictRate: kind.N("restrict_rate")})
	}
	if len(own) == 0 || battle.ArmyPower(own, enemy, float64(Get(r, 49099)), float64(row.N("giant_power"))) < battle.ArmyPower(enemy, own, float64(row.N("giant_power")), float64(Get(r, 49099))) {
		return nil, Deny("army power insufficient")
	}
	// The shipped client has no casualty/reward formulas. Local rule: 10% wounded,
	// XP proportional to enemy giant power, one land per ordinary mission.
	var lost int64
	for _, a := range own {
		n := min(a.Count, (a.Count+9)/10)
		r.Set(Key(14021, a.Type), Get(r, Key(14021, a.Type))+n)
		lost += n
	}
	copper := max(1, row.N("giant_power")/10)
	award := NewAward()
	if err := e.Grant(r, award, 100011, copper); err != nil {
		return nil, err
	}
	if err := e.Grant(r, award, 110005, 1); err != nil {
		return nil, err
	}
	r.Set(1030, id+1)
	r.Set(6030, Get(r, 6030)+lost)
	r.Set(7030, Get(r, 7030)+copper)
	r.Set(8030, Get(r, 8030)+1)
	// Heal this battle's casualties in the same request. Otherwise the client
	// recounts wounded troops and stops one-key before the next heal can run.
	if heal {
		if err := e.healAffordable(r); err != nil {
			return nil, err
		}
	}
	return map[string]any{"seriousInjuryCount": lost, "copper": copper, "land": int64(1)}, nil
}
func (e *Engine) MissionBoss(r *storage.Role) (any, error) {
	mission := Get(r, 1030)
	chapter := mission / 100
	if mission%100 == 0 {
		chapter--
	}
	row := e.Config.Get("MissionChapter", chapter)
	if row == nil || e.Config.Get("MissionFight", mission) != nil || Get(r, Key(2004, 10)) == 0 {
		return nil, Deny("boss is not current")
	}
	own, enemy := battle.Team{}, battle.Team{}
	own.Bonuses = e.godhoodBattleBonuses(r)
	own.Skills = e.combinationCombatSkills(r)
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 {
			return nil, Deny("invalid team ownership")
		}
		if err := e.Require(r, slot["need_con"], 0); err != nil {
			return nil, err
		}
		g, err := e.combatGiant(r, id, slot.N("tid"))
		if err != nil {
			return nil, err
		}
		own.Giants = append(own.Giants, g)
		own.HP += g.HP
		own.Attack += g.Attack
	}
	if len(own.Giants) == 0 {
		return nil, Deny("deploy giants before fighting")
	}
	for i, raw := range row.A("giant_list") {
		g, err := e.combatGiant(r, gameconfig.Number(raw), int64(i+1))
		if err != nil {
			return nil, err
		}
		g.HP = max(1, row.N("hp")/int64(len(row.A("giant_list"))))
		g.MaxHP = g.HP
		g.Attack = max(1, row.N("power")/int64(len(row.A("giant_list")))/10)
		g.Level = 1
		enemy.Giants = append(enemy.Giants, g)
		enemy.HP += g.HP
		enemy.Attack += g.Attack
	}
	if err := e.companionTeam(r, &own); err != nil {
		return nil, err
	}
	state(r)["battle:attempt"]++
	var result battle.Result
	var err error
	if mission == 206 || mission == 306 {
		result, err = e.missionStoryResult(r, mission)
	} else {
		result, err = battle.Run(e.Config, own, enemy, r.ID^mission^state(r)["battle:attempt"])
	}
	if err != nil {
		return nil, err
	}
	award := NewAward()
	if result.Win {
		if err := e.Grant(r, award, 100011, max(1, row.N("power")/5)); err != nil {
			return nil, err
		}
		if err := e.Grant(r, award, 110005, 10); err != nil {
			return nil, err
		}
		r.Set(1030, (chapter+1)*100+1)
		r.Set(7030, Get(r, 7030)+max(1, row.N("power")/5))
		r.Set(8030, Get(r, 8030)+10)
	}
	state(r)["battle:last:mission"] = mission
	state(r)["battle:last:round"] = int64(result.Round)
	state(r)["battle:last:win"] = 0
	if result.Win {
		state(r)["battle:last:win"] = 1
	}
	return map[string]any{"result": result, "award": award}, nil
}
func (e *Engine) MissionReward(r *storage.Role) (any, error) {
	last := Get(r, 15030)
	for _, row := range e.Config.Tables["MissionAchieve"] {
		if row.N("tid") <= last {
			continue
		}
		if Get(r, 1030)/100-1 < row.N("tid") {
			return nil, Deny("chapter achievement incomplete")
		}
		a := NewAward()
		ids, counts := row.A("item_list"), row.A("item_count_list")
		if len(ids) != len(counts) {
			return nil, Deny("invalid chapter award")
		}
		for i, id := range ids {
			if err := e.Grant(r, a, gameconfig.Number(id), gameconfig.Number(counts[i])); err != nil {
				return nil, err
			}
		}
		r.Set(15030, row.N("tid"))
		return map[string]any{"award": a}, nil
	}
	return nil, Deny(fmt.Sprintf("all chapter awards claimed after %d", last))
}
