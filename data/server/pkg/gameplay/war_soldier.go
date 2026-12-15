package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarSoldierStats struct {
	Kind        int64                     `json:"kind"`
	Soldier     int64                     `json:"soldier"`
	Count       int64                     `json:"count"`
	Attack      float64                   `json:"attack"`
	HP          float64                   `json:"hp"`
	SinglePower float64                   `json:"singlePower"`
	MasteryRate int64                     `json:"masteryRate"`
	TrainFlat   int64                     `json:"trainFlat"`
	TrainRate   int64                     `json:"trainRate"`
	Power       int64                     `json:"power"`
	Sources     map[int64]map[int64]int64 `json:"sources"`
}

// Source inventory is constrained by cfg556: base101, Tech405, Mastery158.
// Every skill referenced by a config skill field for these six effects was
// checked; only Tech and Mastery contribute. This is not role.getAllProp.
func (e *Engine) WarSoldierProjection(r *storage.Role, kind, count int64) (WarSoldierStats, error) {
	out := WarSoldierStats{Kind: kind, Count: count, Soldier: Get(r, Key(2021, kind)), Sources: map[int64]map[int64]int64{}}
	row := e.Config.Get("Soldier", out.Soldier)
	if e.Config.Get("SoldierType", kind) == nil || row == nil || row.N("type") != kind || count < 0 || count > 9007199254740991 {
		return out, Deny("invalid actual war soldier")
	}
	values := map[int64]int64{}
	apply := func(source, effect, arg, value int64) {
		ef := e.Config.Get("Effect", effect)
		if ef == nil {
			return
		}
		p := ef.N("prop")
		if p != 301 && p != 302 && p != 309 && p != 310 && p != 330 {
			return
		}
		if ef.N("code_range") != 121 && (ef.N("code_range") != 3 || arg != kind) {
			return
		}
		if out.Sources[source] == nil {
			out.Sources[source] = map[int64]int64{}
		}
		out.Sources[source][arg*10000+effect] += value
		values[p] += value
	}
	apply(101, 4001, kind, row.N("dmg"))
	apply(101, 4002, kind, row.N("hp"))
	skills := func(source int64, ids []any, lv int64) error {
		if lv <= 0 {
			return nil
		}
		for _, id := range ids {
			s := e.Config.Get("Skill", gameconfig.Number(id))
			if s == nil {
				return Deny("invalid war skill")
			}
			switch s.N("effect") {
			case 4001, 4002, 4013, 4014, 4100, 4101:
			default:
				continue
			}
			v, err := e.SkillValue(s.N("tid"), lv)
			if err != nil {
				return err
			}
			apply(source, s.N("effect"), s.N("effect_arg"), v)
		}
		return nil
	}
	for _, tech := range e.Config.Tables["Tech"] {
		if Get(r, Key(1012, tech.N("tid"))) > 0 {
			if err := skills(tech.N("tid")*10000+405, tech.A("skills"), 1); err != nil {
				return out, err
			}
		}
	}
	for _, mastery := range e.Config.Tables["Mastery"] {
		if err := skills(mastery.N("tid")*10000+158, mastery.A("skill"), Get(r, Key(3107, mastery.N("tid")))); err != nil {
			return out, err
		}
	}
	out.Attack = float64(values[301]) * (1 + float64(values[309])/1000)
	out.HP = float64(values[302]) * (1 + float64(values[310])/1000)
	denominator := e.Config.Constants.N("SINGLE_SOLDIER_POWER_RATE")
	if denominator <= 0 {
		return out, Deny("war power denominator missing")
	}
	out.SinglePower = out.Attack * out.HP / float64(denominator)
	out.MasteryRate = values[330]
	if Get(r, 62041) != 0 {
		level := Get(r, Key(59041, kind))
		steps := e.warTrainSteps()
		if len(steps) == 0 {
			return out, Deny("war training steps missing")
		}
		previous := int64(0)
		out.TrainFlat = steps[len(steps)-1].N("power")
		for _, step := range steps {
			n := min(level, step.N("lv_limit")) - previous
			if n > 0 {
				out.TrainRate += n * step.N("power_rate")
			}
			previous = step.N("lv_limit")
			if level <= previous {
				out.TrainFlat = step.N("power")
				break
			}
		}
	}
	power := math.Ceil(float64(count) * (out.SinglePower + float64(out.TrainFlat)) * (1 + float64(out.MasteryRate+out.TrainRate)/1000))
	if math.IsNaN(power) || math.IsInf(power, 0) || power < 0 || power > 9007199254740991 {
		return out, Deny("war soldier power overflow")
	}
	out.Power = int64(power)
	return out, nil
}
func (e *Engine) warTrainSteps() []gameconfig.Row {
	rows := append([]gameconfig.Row(nil), e.Config.Tables["WarTrainStep"]...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].N("lv_limit") < rows[j].N("lv_limit") })
	return rows
}
func (e *Engine) warTrainLevel(level int64) gameconfig.Row {
	for _, r := range e.Config.Tables["WarTrainLv"] {
		if r.N("lv") == level {
			return r
		}
	}
	return nil
}

// Initialize only the training projection after the actual module has opened.
// This does not create a war season, mess_time, troops, cities, or rewards.
// Level one is the first configured carry/training tier (local bootstrap rule).
func (e *Engine) WarTrainingSync(r *storage.Role) error {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil
	}
	for _, typ := range e.Config.Tables["SoldierType"] {
		kind := typ.N("tid")
		lv := Get(r, Key(51041, kind))
		if lv == 0 {
			lv = 1
		}
		row := e.warTrainLevel(lv)
		if row == nil {
			return Deny("invalid persisted war carry level")
		}
		r.Set(Key(51041, kind), lv)
		r.Set(Key(37041, kind), row.N("soldier_count"))
		if Get(r, 62041) != 0 && Get(r, Key(59041, kind)) == 0 {
			r.Set(Key(59041, kind), 1)
		}
	}
	return nil
}

func (e *Engine) WarTraining(r *storage.Role, op string, kind int64, fast bool) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 || e.Config.Get("SoldierType", kind) == nil || e.Config.Get("Soldier", Get(r, Key(2021, kind))) == nil {
		return nil, Deny("war training unavailable")
	}
	if err := e.WarTrainingSync(r); err != nil {
		return nil, err
	}
	switch op {
	case "trainLvUp":
		level := Get(r, Key(51041, kind))
		current, next := e.warTrainLevel(level), e.warTrainLevel(level+1)
		if current == nil || next == nil {
			return nil, Deny("war carry level unavailable")
		}
		// 2104 is actual same-type giant power, never overall role power62099.
		if Get(r, Key(55099, kind)) < current.N("arm_count") {
			return nil, Deny("same-type giant power insufficient")
		}
		r.Set(Key(51041, kind), level+1)
		r.Set(Key(37041, kind), next.N("soldier_count"))
		return nil, nil
	case "soldierLvUp":
		if Get(r, 62041) == 0 {
			return nil, Deny("war soldier advanced training closed")
		}
		steps := e.warTrainSteps()
		if len(steps) == 0 {
			return nil, Deny("war training config missing")
		}
		lv := Get(r, Key(59041, kind))
		if lv < 1 {
			return nil, Deny("war soldier training not initialized")
		}
		total := int64(0)
		for _, k := range e.Config.Tables["SoldierType"] {
			total += Get(r, Key(59041, k.N("tid")))
		}
		limit := 1
		if fast {
			limit = 10
		}
		cost, done := int64(0), 0
		available := Get(r, Key(13005, e.Config.Constants.N("WAR_SOLDIER_LV_UP_ITEM")))
		for done < limit && lv < int64(steps[len(steps)-1].N("lv_limit")) {
			blocked := false
			for i, step := range steps {
				if lv == step.N("lv_limit") && i+1 < len(steps) && total < steps[i+1].N("total_lv") {
					blocked = true
					break
				}
			}
			if blocked {
				break
			}
			n, err := e.CurveValue(e.Config.Constants.N("WAR_SOLDIER_LV_UP_COST"), lv)
			if err != nil {
				return nil, err
			}
			if n <= 0 || cost+n > available {
				break
			}
			cost += n
			lv++
			total++
			done++
		}
		if done == 0 {
			return nil, Deny("training cost, cap or total-level gate unmet")
		}
		if err := Spend(r, e.Config.Constants.N("WAR_SOLDIER_LV_UP_ITEM"), cost); err != nil {
			return nil, err
		}
		r.Set(Key(59041, kind), lv)
		return nil, nil
	}
	return nil, Deny("unknown war training operation")
}

func (e *Engine) WarMassNPC(eventTid int64) ([]WarSoldierStats, error) {
	event := e.Config.Get("GrabMassEvent", eventTid)
	npc := e.Config.Get("WarSoldierNpc", event.N("npc_tid"))
	if event == nil || npc == nil {
		return nil, Deny("unknown actual mass NPC")
	}
	ids, counts, powers := npc.A("soldier_tid_list"), npc.A("soldier_count_list"), npc.A("per_power_list")
	if len(ids) == 0 || len(ids) != len(counts) || len(ids) != len(powers) {
		return nil, Deny("invalid mass NPC")
	}
	out := []WarSoldierStats{}
	for i, id := range ids {
		s := e.Config.Get("Soldier", gameconfig.Number(id))
		n, p := gameconfig.Number(counts[i]), gameconfig.Number(powers[i])
		if s == nil || n <= 0 || p <= 0 {
			return nil, Deny("invalid mass NPC soldier")
		}
		out = append(out, WarSoldierStats{Kind: s.N("type"), Soldier: s.N("tid"), Count: n, SinglePower: float64(p), Power: n * p})
	}
	return out, nil
}
