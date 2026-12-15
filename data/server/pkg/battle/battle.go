// Package battle owns bounded, deterministic combat, independent of storage and sockets.
package battle

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"shiguang/pkg/gameconfig"
)

type ExtraEffect struct {
	EffectTid int64 `json:"effectTid"`
	Lv        int64 `json:"lv"`
}

type Giant struct {
	ExtraEffects []ExtraEffect `json:"extraEffects,omitempty"`
	Tid          int64         `json:"tid"`
	Slot         int64         `json:"slotTid"`
	Skin         int64         `json:"skinTid"`
	Skill        int64         `json:"skillTid"`
	Level        int64         `json:"skillLv"`
	Attack       int64         `json:"attack"`
	HP           int64         `json:"hp"`
	MaxHP        int64         `json:"maxHp"`
	Power        int64         `json:"power"`
	PreSkill     int64         `json:"preSkillTid"`
	Divinity     int64         `json:"divinity,omitempty"`
}
type ExtraSkill struct {
	Passive  bool  `json:"-"`
	Tid      int64 `json:"tid"`
	Level    int64 `json:"level"`
	GiantTid int64 `json:"giantTid"`
}
type Team struct {
	RoleID       int64           `json:"roleId,omitempty"`
	Name         string          `json:"name,omitempty"`
	BossTid      int64           `json:"bossTid,omitempty"`
	Params       []int64         `json:"params,omitempty"`
	CarTid       int64           `json:"carTid"`
	Skills       []ExtraSkill    `json:"skills"`
	Giants       []Giant         `json:"giants"`
	HP           int64           `json:"hp"`
	MaxHP        int64           `json:"maxHp"`
	Attack       int64           `json:"attack"`
	Leadership   int64           `json:"leadership"`
	Pets         []int64         `json:"pets"`
	Ploys        []any           `json:"ployList"`
	Attrs        []any           `json:"attrs"`
	Bonuses      map[int64]int64 `json:"-"`
	EnemyBonuses map[int64]int64 `json:"-"`
}
type Report struct {
	Fighters [2]Team `json:"fighterList"`
	Items    [][]any `json:"itemList"`
}
type Result struct {
	RemainingHP [2]int64 `json:"-" msgpack:"-"`
	Damage      int64    `json:"-" msgpack:"-"`
	Win         bool     `json:"win" msgpack:"win"`
	Type        int      `json:"type" msgpack:"type"`
	Round       int      `json:"round" msgpack:"round"`
	Report      string   `json:"report" msgpack:"report"`
	ReportID    string   `json:"reportId" msgpack:"reportId"`
}
type modifier struct {
	attr, value int64
	expires     int
	buff        int64
}
type fighter struct {
	team       Team
	hp, shield int64
	mods       []modifier
	buffs      []*activeBuff
}
type fight struct {
	teamPve       bool
	cfg           *gameconfig.Catalog
	rng           *rand.Rand
	f             [2]fighter
	report        Report
	round, budget int
	nextBuff      int64
	currentBuff   *activeBuff
	skillType     int64
	attacks       [2]int64
	bossDamage    int64
}

func clamp(n, lo, hi int64) int64 { return max(lo, min(hi, n)) }
func scale(n, rate int64) int64 {
	return int64(math.Min(1e15, math.Max(0, float64(n)*float64(rate)/1000)))
}
func at(v []any, i int) int64 {
	if i >= len(v) {
		return 0
	}
	return gameconfig.Number(v[i])
}
func curve(v []any, offset int, lv int64) int64 { return at(v, offset) + at(v, offset+1)*max(0, lv-1) }

func Run(cfg *gameconfig.Catalog, a, b Team, seed int64) (Result, error) {
	return RunRounds(cfg, a, b, seed, 50)
}

// RunRounds keeps mode-specific round limits inside the authoritative fight.
func RunRounds(cfg *gameconfig.Catalog, a, b Team, seed int64, rounds int) (Result, error) {
	return runRounds(cfg, a, b, seed, rounds, false, false)
}
func RunTeamPve(cfg *gameconfig.Catalog, a, b Team, seed int64) (Result, error) {
	return runRounds(cfg, a, b, seed, 50, true, false)
}
func RunTeamPveOrder(cfg *gameconfig.Catalog, a, b Team, seed int64, enemyFirst bool) (Result, error) {
	return runRounds(cfg, a, b, seed, 50, true, enemyFirst)
}
func runRounds(cfg *gameconfig.Catalog, a, b Team, seed int64, rounds int, teamPve, enemyFirst bool, preserveHP ...bool) (Result, error) {
	if rounds < 1 || rounds > 50 {
		return Result{}, fmt.Errorf("invalid combat round limit")
	}
	f := &fight{cfg: cfg, rng: rand.New(rand.NewSource(seed)), budget: 20000, teamPve: teamPve}
	for i, t := range [2]Team{a, b} {
		if len(t.Giants) == 0 && t.BossTid == 0 || len(t.Giants) > 25 || t.HP <= 0 || t.HP > 1e15 || t.Attack <= 0 || t.Attack > 1e15 {
			return Result{}, fmt.Errorf("invalid combat team")
		}
		if t.BossTid != 0 && (i != 1 || cfg.Get("FightBoss", t.BossTid) == nil || (!teamPve && len(t.Giants) != 0)) {
			return Result{}, fmt.Errorf("invalid boss team")
		}
		if t.BossTid != 0 && len(cfg.Get("FightBoss", t.BossTid).A("skill_list")) == 0 {
			return Result{}, fmt.Errorf("boss skills missing")
		}
		slots := map[int64]bool{}
		// Book suits (59 in cfg556) coexist with cars and giant-bound skills.
		if len(t.Skills) > 128 {
			return Result{}, fmt.Errorf("too many extra skills")
		}
		for _, s := range t.Skills {
			if s.Level < 1 || s.Level > 1000 || cfg.Get("FightSkill", s.Tid) == nil {
				return Result{}, fmt.Errorf("invalid extra skill")
			}
		}
		for _, g := range t.Giants {
			if g.Slot <= 0 || slots[g.Slot] || g.Level < 0 || g.Level > 1000 {
				return Result{}, fmt.Errorf("invalid combat giant")
			}
			slots[g.Slot] = true
			if len(g.ExtraEffects) > 4 {
				return Result{}, fmt.Errorf("too many treasure extras")
			}
			for _, x := range g.ExtraEffects {
				if !SupportsTreasureExtra(cfg, x.EffectTid) || x.Lv < 1 || x.Lv > 1000 {
					return Result{}, fmt.Errorf("unsupported treasure extra")
				}
			}
		}
		if len(preserveHP) > 0 && preserveHP[0] {
			if t.MaxHP < t.HP || t.MaxHP > 1e15 {
				return Result{}, fmt.Errorf("invalid persistent combat HP")
			}
		} else {
			t.MaxHP = t.HP
		}
		if len(t.Pets) > 3 {
			return Result{}, fmt.Errorf("too many combat pets")
		}
		pets := map[int64]bool{}
		for _, id := range t.Pets {
			if cfg.Get("PetEvolve", id) == nil || pets[id] {
				return Result{}, fmt.Errorf("invalid combat pet")
			}
			pets[id] = true
		}
		if t.Pets == nil {
			t.Pets = []int64{}
		}
		t.Ploys = []any{}
		t.Attrs = []any{}
		f.f[i] = fighter{team: t, hp: t.HP}
		for attr, value := range t.Bonuses {
			f.f[i].mods = append(f.f[i].mods, modifier{attr: attr, value: value})
		}
		for attr, value := range [2]Team{b, a}[i].EnemyBonuses {
			if attr < 101 || attr > 167 || value < 0 || value > 100000 {
				return Result{}, fmt.Errorf("invalid opposing combat ratio")
			}
			f.f[i].mods = append(f.f[i].mods, modifier{attr: attr, value: -value})
		}
		f.report.Fighters[i] = t
	}
	f.round = 1
	for side := 0; side < 2; side++ {
		for _, skill := range f.f[side].team.Skills {
			if skill.Passive {
				if f.teamPveIgnoredStrategy(side, skill.Tid) {
					continue
				}
				for _, id := range cfg.Get("FightSkill", skill.Tid).A("effect_list") {
					f.effect(side, gameconfig.Number(id), skill.Level, 0, 0)
				}
			}
		}
		for _, g := range f.f[side].team.Giants {
			for _, x := range g.ExtraEffects {
				f.effect(side, x.EffectTid, x.Lv, 0, 0)
			}
			if g.PreSkill > 0 {
				for _, id := range cfg.Get("FightSkill", g.PreSkill).A("effect_list") {
					f.effect(side, gameconfig.Number(id), g.Level, 0, 0)
				}
			}
		}
	}
	if teamPve {
		f.emit(0, 17, 0)
		f.emit(1, 17, 0)
		f.emit(0, 18, 0)
		f.emit(1, 18, 0)
	}
	for f.round = 1; f.round <= rounds; f.round++ {
		f.report.Items = append(f.report.Items, []any{0, f.round})
		f.emit(0, 1, 0)
		f.emit(1, 1, 0)
		for turn := 0; turn < 2; turn++ {
			side := turn
			if enemyFirst {
				side = 1 - turn
			}
			if f.f[side].hp <= 0 || f.f[1-side].hp <= 0 {
				break
			}
			skill, lv, slot := int64(1), int64(1), int64(0)
			g := Giant{}
			mixed := teamPve && f.f[side].team.BossTid != 0 && len(f.f[side].team.Giants) > 0
			if boss := f.f[side].team.BossTid; boss != 0 && (!mixed || f.round%2 == 1) {
				row := cfg.Get("FightBoss", boss)
				i := (f.round - 1) % len(row.A("skill_list"))
				g.Skill, g.Level = at(row.A("skill_list"), i), at(row.A("skill_lv_list"), i)
				remaining := f.bossDamage
				for _, stage := range cfg.Tables["FightBossDamage"] {
					if mixed {
						break
					} // mixed pool keeps army + first boss attack
					if stage.N("boss") == boss {
						f.f[side].team.Attack = stage.N("attack")
						if remaining < stage.N("hp") {
							break
						}
						remaining -= stage.N("hp")
					}
				}
			} else {
				index := f.round - 1
				if mixed {
					index = f.round/2 - 1
				}
				g = f.f[side].team.Giants[index%len(f.f[side].team.Giants)]
			}
			row := cfg.Get("FightSkill", g.Skill)
			if f.hasState(side, 2) || f.hasState(side, 7) {
				continue
			}
			if row != nil && g.Level > 0 && !f.hasState(side, 5) && f.rng.Int63n(1000) < clamp(row.N("probability"), 0, 1000) {
				skill, lv, slot = g.Skill, g.Level, g.Slot
			}
			if skill == 1 && f.hasState(side, 1) {
				continue
			}
			f.skillType = cfg.Get("FightSkill", skill).N("type")
			f.attacks[side]++
			f.emit(side, 3, 0)
			f.emit(1-side, 4, 0)
			f.emit(side, 20, 0)
			if f.f[side].hp <= 0 || f.f[1-side].hp <= 0 {
				break
			}
			f.emit(side, 13, 0)
			f.emit(1-side, 14, 0)
			f.report.Items = append(f.report.Items, []any{1, side, 1 - side, skill, slot})
			effects := cfg.Get("FightSkill", skill).A("effect_list")
			if len(effects) == 0 {
				effects = []any{int64(1)}
			}
			for _, id := range effects {
				f.effect(side, gameconfig.Number(id), lv, 0, 0)
			}
			f.emit(side, 15, 0)
			f.emit(1-side, 16, 0)
			f.emit(side, 9, 0)
			f.emit(1-side, 10, 0)
			// Extra combination actives roll once after the team's regular action.
			// They share silence, death, recursion and effect-budget boundaries.
			for _, extra := range f.f[side].team.Skills {
				if extra.Passive {
					continue
				}
				if f.f[side].hp <= 0 || f.f[1-side].hp <= 0 || f.hasState(side, 5) {
					break
				}
				row := cfg.Get("FightSkill", extra.Tid)
				if f.rng.Int63n(1000) >= clamp(row.N("probability"), 0, 1000) {
					continue
				}
				if f.teamPveIgnoredStrategy(side, extra.Tid) {
					continue
				}
				f.skillType = row.N("type")
				f.report.Items = append(f.report.Items, []any{1, side, 1 - side, extra.Tid, int64(0)})
				f.emit(side, 13, 0)
				f.emit(1-side, 14, 0)
				for _, id := range row.A("effect_list") {
					f.effect(side, gameconfig.Number(id), extra.Level, 0, 0)
				}
				f.emit(side, 15, 0)
				f.emit(1-side, 16, 0)
			}
			if f.f[1-side].hp <= 0 {
				slots := []int64{}
				for _, g := range f.f[1-side].team.Giants {
					slots = append(slots, g.Slot)
				}
				f.report.Items = append(f.report.Items, []any{8, 1 - side, slots, 0, false})
			}
		}
		f.emit(0, 2, 0)
		f.emit(1, 2, 0)
		f.expireBuffs()
		if f.f[0].hp <= 0 || f.f[1].hp <= 0 {
			break
		}
	}
	if f.budget <= 0 {
		return Result{}, fmt.Errorf("combat effect budget exhausted")
	}
	data, err := json.Marshal(f.report)
	if err != nil {
		return Result{}, err
	}
	// A time limit is a defender victory; it cannot create an automatic win.
	typ := 0
	if b.BossTid != 0 {
		typ = 3
	}
	return Result{RemainingHP: [2]int64{f.f[0].hp, f.f[1].hp}, Win: f.f[1].hp <= 0 && f.f[0].hp > 0, Type: typ, Damage: f.bossDamage, Round: min(f.round, rounds), Report: string(data), ReportID: ""}, nil
}
func (f *fight) attr(side int, attr int64) int64 {
	var n int64
	switch attr {
	case 121:
		n = f.teamPveAttack(side)
	case 122:
		n = f.f[side].team.Leadership
	case 123:
		n = f.f[side].team.MaxHP
	case 124:
		n = f.f[side].hp
	case 129:
		for _, g := range f.f[side].team.Giants {
			n += g.Divinity
		}
	}
	for _, m := range f.f[side].mods {
		if m.attr == attr && (m.expires == 0 || m.expires >= f.round) {
			n += m.value
		}
	}
	if attr >= 121 {
		return clamp(n, 0, 1000000000000000)
	}
	return clamp(n, -900, 100000)
}
func (f *fight) effect(side int, id, lv int64, depth, expires int) {
	f.budget--
	if depth > 12 || f.budget <= 0 {
		return
	}
	e := f.cfg.Get("FightEffect", id)
	if e == nil {
		return
	}
	if f.rng.Int63n(1000) >= clamp(curve(e.A("probability"), 0, lv), 0, 1000) {
		return
	}
	target := 1 - side
	if e.N("target") == 1 {
		target = side
	}
	v := e.A("value")
	switch e.N("type") {
	case 1:
		// Buff duration, event triggers and effect lists come from the configuration.
		for _, list := range v {
			ids, _ := list.([]any)
			for _, raw := range ids {
				f.addBuff(target, side, gameconfig.Number(raw), lv, depth+1)
			}
		}
	case 2:
		n := scale(f.teamPveAttack(side), clamp(curve(v, 0, lv), 0, 100000))
		n = scale(n, 1000+f.teamPveDamageRate(side, 103, 137))
		n = scale(n, 1000-clamp(f.teamPveDamageRate(target, 104, 138), -900, 900))
		if e.N("dmg_type") == 1 {
			n = scale(n, 1000+f.attr(side, 105))
			n = scale(n, 1000-clamp(f.attr(target, 106), -900, 900))
		} else {
			n = scale(n, 1000+f.attr(side, 107))
			n = scale(n, 1000-clamp(f.attr(target, 108), -900, 900))
		}
		f.damage(target, id, f.teamPveArmourDamage(side, target, n), depth+1)
		if e.N("dmg_type") == 1 {
			f.teamPveChongMing(side, target, id, depth+1)
		}
	case 3:
		n := min(f.f[target].team.MaxHP-f.f[target].hp, f.healing(target, scale(f.f[target].team.MaxHP, clamp(curve(v, 2, lv), 0, 1000))))
		f.f[target].hp += n
		f.report.Items = append(f.report.Items, []any{5, id, target, n})
		if n > 0 {
			f.emit(target, 12, depth+1)
		}
	case 5, 6:
		uid := int64(0)
		if f.currentBuff != nil {
			uid = f.currentBuff.uid
		}
		f.f[target].mods = append(f.f[target].mods, modifier{at(v, 0), curve(v, 1, lv), expires, uid})
	case 4:
		base := f.teamPveAttack(side)
		if at(v, 1) == 123 {
			base = f.f[target].team.MaxHP
		}
		f.f[target].shield = min(f.f[target].team.MaxHP, f.f[target].shield+scale(base, clamp(curve(v, 2, lv), 0, 10000)))
		f.emit(target, 25, depth+1)
	case 7:
		f.specialDamage(side, target, id, scale(f.teamPveAttack(side), clamp(curve(v, 0, lv), 0, 100000)), depth+1)
	case 8:
		source := side
		if f.currentBuff != nil {
			source = f.currentBuff.source
		}
		base := f.teamPveAttack(source)
		if at(v, 1) == 123 {
			base = f.f[target].team.MaxHP
		}
		f.specialDamage(source, target, id, scale(base, clamp(curve(v, 2, lv), 0, 10000)), depth+1)
	case 9:
		for _, raw := range v {
			f.castTriggered(side, gameconfig.Number(raw), lv, depth+1)
		}
	case 11, 32:
		// Revival visuals are referenced by this effect's values. The missing
		// native rule is represented by a single 30% team-health revival.
		if f.f[target].hp == 0 {
			n := max(1, scale(f.f[target].team.MaxHP, 300))
			f.f[target].hp = n
			f.report.Items = append(f.report.Items, []any{5, id, target, n})
			f.emit(target, 19, depth+1)
		}
	case 15:
		if len(v) >= 2 {
			ids, _ := v[0].([]any)
			weights, _ := v[1].([]any)
			var sum int64
			for _, w := range weights {
				sum += max(0, gameconfig.Number(w))
			}
			if sum > 0 && len(ids) == len(weights) {
				pick := f.rng.Int63n(sum)
				for i, w := range weights {
					pick -= max(0, gameconfig.Number(w))
					if pick < 0 {
						f.effect(side, gameconfig.Number(ids[i]), lv, depth+1, expires)
						break
					}
				}
			}
		}
	default:
		f.specialEffect(side, target, e, lv, depth, expires)
	}
	for _, child := range e.A("child_effect_list") {
		f.effect(side, gameconfig.Number(child), lv, depth+1, expires)
	}
}

// These ratios use the engine's existing thousandth units. The native special
// damage categories are unavailable: the documented local policy treats direct
// non-type2 damage as special, while ordinary type2 damage remains unchanged.
func (f *fight) inventRatio(side int, attr int64) int64 {
	var total int64
	for _, m := range f.f[side].mods {
		if m.attr == attr && (m.expires == 0 || m.expires >= f.round) {
			total += clamp(m.value, -100000, 100000)
		}
	}
	return clamp(total, -900, 100000)
}
func (f *fight) healing(target int, n int64) int64 { return scale(n, 1000+f.inventRatio(target, 116)) }
func (f *fight) specialDamage(side, target int, id, n int64, depth int) {
	n = scale(n, 1000+f.inventRatio(side, 159))
	n = scale(n, 1000-clamp(f.inventRatio(target, 147), -900, 900))
	f.damage(target, id, f.teamPveArmourDamage(side, target, n), depth)
}

type Army struct {
	Type, Count  int64
	Power        float64
	Restricts    int64
	RestrictRate int64
}

// ArmyPower mirrors dd.soldierFight.calcPower, including giant and troop counters.
func ArmyPower(army, enemy []Army, giant, enemyGiant float64) float64 {
	factor := 1.0
	if giant+enemyGiant > 0 {
		factor = math.Max(1, 2*giant/(giant+enemyGiant))
	}
	var total float64
	for _, a := range army {
		var count int64
		for _, b := range enemy {
			if b.Type == a.Restricts {
				count += b.Count
			}
		}
		matched := min(a.Count, count)
		total += a.Power * factor * (float64(a.Count) + float64(matched)*float64(a.RestrictRate)/1000)
	}
	return math.Ceil(total)
}

// RunPersistentHP preserves authoritative maximum HP during successive attacks.
func RunPersistentHP(cfg *gameconfig.Catalog, a, b Team, seed int64) (Result, error) {
	return runRounds(cfg, a, b, seed, 50, false, false, true)
}
