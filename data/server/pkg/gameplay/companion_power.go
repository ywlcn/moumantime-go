package gameplay

import (
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) companionPower(r *storage.Role) (int64, error) {
	power, err := e.petExtraPower(r)
	if err != nil {
		return 0, err
	}
	school, err := e.schoolGiantPower(r)
	if err != nil {
		return 0, err
	}
	power += school
	holy, err := e.PetHolyPower(r)
	if err != nil {
		return 0, err
	}
	power += holy
	treasure, err := e.TreasurePower(r)
	if err != nil {
		return 0, err
	}
	power += treasure
	ploy, err := e.PloyPower(r)
	if err != nil {
		return 0, err
	}
	power += ploy
	invent, err := e.InventPower(r)
	if err != nil {
		return 0, err
	}
	power += invent
	song, err := e.SongPower(r)
	if err != nil {
		return 0, err
	}
	power += song
	tang, err := e.TangMarketPower(r)
	if err != nil {
		return 0, err
	}
	power += tang
	astrology, err := e.AstrologyPower(r)
	if err != nil {
		return 0, err
	}
	power += astrology
	// EgyptSync rebuilds this from actual buildings, technology and production.
	power += Get(r, 3113)
	for _, row := range e.Config.Tables["Book"] {
		id := row.N("tid")
		quality := e.Config.Get("Item", id).N("quality")
		if lv := Get(r, Key(5163, id)); lv > 0 {
			power += e.bookCost("BookLevelCost", "level", quality, lv).N("power")
			power += e.bookCost("BookStarCost", "star", quality, Get(r, Key(6163, id))).N("power")
		}
	}
	for _, row := range e.Config.Tables["BookSuit"] {
		if lv := Get(r, Key(7163, row.N("tid"))); lv > 0 && lv <= int64(len(row.A("power"))) {
			power += gameconfig.Number(row.A("power")[lv-1])
		}
	}
	if row := e.Config.Get("GiantStarResonanceLevel", Get(r, 2094)); row != nil {
		power += row.N("add_power")
	}
	if row := e.carLevel(r); row != nil {
		power += row.N("add_power")
	}
	for _, car := range e.Config.Tables["Car"] {
		if Get(r, Key(1098, car.N("tid"))) > 0 {
			power += car.N("add_power")
		}
	}
	addCurve := func(curve, lv int64) error {
		if curve == 0 {
			return nil
		}
		v, err := e.CurveValue(curve, lv)
		if err != nil {
			return err
		}
		power += v
		return nil
	}
	for _, pet := range e.Config.Tables["Pet"] {
		id := pet.N("tid")
		if Get(r, Key(1071, id)) == 0 || pet.B("holy") {
			continue
		}
		power += pet.N("add_power")
		if err := addCurve(pet.N("level_power"), Get(r, Key(2071, id))); err != nil {
			return 0, err
		}
		if err := addCurve(pet.N("star_power"), Get(r, Key(3071, id))); err != nil {
			return 0, err
		}
	}
	for _, suit := range e.Config.Tables["PetSuit"] {
		if lv := Get(r, Key(4071, suit.N("tid"))); lv > 0 {
			if err := addCurve(suit.N("level_power"), lv); err != nil {
				return 0, err
			}
		}
	}
	for _, m := range e.Config.Tables["Mate"] {
		id := m.N("tid")
		if Get(r, Key(1023, id)) == 0 {
			continue
		}
		power += m.N("add_power")
		q := e.mateQuality(r, id)
		curve := q.N("power_config")
		if Get(r, Key(6023, id)) > 0 && q.N("rare_power_config") > 0 {
			curve = q.N("rare_power_config")
		}
		if err := addCurve(curve, Get(r, Key(12023, id))); err != nil {
			return 0, err
		}
		for i, raw := range m.A("art_skill") {
			if err := addCurve(e.Config.Get("MateArtSkill", gameconfig.Number(raw)).N("power_config"), Get(r, Key(15023, id*10+int64(i)))); err != nil {
				return 0, err
			}
		}
	}
	for _, skin := range e.Config.Tables["MateSkin"] {
		if lv := Get(r, Key(4023, skin.N("tid"))); lv > 0 && Get(r, Key(1023, skin.N("mate"))) > 0 {
			if err := addCurve(skin.N("power_config"), lv); err != nil {
				return 0, err
			}
		}
	}
	for _, slot := range e.Config.Tables["AssistSlot"] {
		id := slot.N("tid")
		lv := Get(r, Key(4093, id))
		if slot.N("type") != 0 || lv == 0 {
			continue
		}
		sums, counts := [2]float64{}, [2]int64{}
		for _, p := range e.Config.Tables["AssistPropLib"] {
			if p.N("slot") != id || Get(r, Key(25093, p.N("tid"))) == 0 {
				continue
			}
			typ := e.Config.Get("AssistEffect", p.N("effect")).N("type")
			if typ < 0 || typ > 1 {
				return 0, Deny("invalid advisor effect type")
			}
			key := "ASSIST_LEVEL_PROP_POWER_RATE"
			if typ == 1 {
				key = "ASSIST_QUALITY_PROP_POWER_RATE"
			}
			bounds := e.Config.Constants.A(key)
			if len(bounds) != 2 {
				return 0, Deny("invalid advisor power bounds")
			}
			lo, hi := gameconfig.Number(bounds[0]), gameconfig.Number(bounds[1])
			sums[typ] += float64(lo) + math.Ceil(float64((hi-lo)*Get(r, Key(7093, p.N("tid"))))/1000)
			counts[typ]++
		}
		for i := range sums {
			if counts[i] > 0 {
				sums[i] /= float64(counts[i])
			}
		}
		power += int64(math.Ceil(float64(e.Config.Get("AssistQuality", Get(r, Key(3093, id))).N("add_power")) * sums[1] / 1000 * float64(e.Config.Get("AssistLevel", lv).N("add_power")) * sums[0] / 1000))
	}
	return power, nil
}

func (e *Engine) companionTeam(r *storage.Role, team *battle.Team) error {
	if err := e.petTeam(r, team); err != nil {
		return err
	}
	for _, row := range e.Config.Tables["BookSuit"] {
		if lv := Get(r, Key(7163, row.N("tid"))); lv > 0 && row.N("fight_skill") != 0 {
			team.Skills = append(team.Skills, battle.ExtraSkill{Tid: row.N("fight_skill"), Level: lv, Passive: true})
		}
	}
	if car := Get(r, 2098); car != 0 && Get(r, Key(1098, car)) != 0 {
		if row := e.carLevel(r); row != nil && row.N("fight_skill") != 0 {
			team.CarTid = car
			team.Skills = append(team.Skills, battle.ExtraSkill{Tid: row.N("fight_skill"), Level: row.N("fight_skill_lv"), Passive: true})
		}
	}
	var extraHP int64
	if err := e.companionEffects(r, func(effect, arg, v int64) error {
		switch e.Config.Get("Effect", effect).N("prop") {
		case 108:
			team.Attack += v
		case 109:
			extraHP += v
		}
		return nil
	}); err != nil {
		return err
	}
	if extraHP > 0 && len(team.Giants) > 0 {
		var baseHP int64
		for _, g := range team.Giants {
			baseHP += g.MaxHP
		}
		if extraHP > 1e14 {
			return Deny("invalid team bonus health")
		}
		// Preview teams may carry identities without per-giant statistics.
		if baseHP > 0 {
			team.Giants = append([]battle.Giant(nil), team.Giants...)
			remaining := extraHP
			for i := range team.Giants {
				add := remaining
				if i != len(team.Giants)-1 {
					add = min(remaining, int64(math.Floor(float64(extraHP)*float64(team.Giants[i].MaxHP)/float64(baseHP))))
				}
				team.Giants[i].HP += add
				team.Giants[i].MaxHP += add
				remaining -= add
			}
		}
	}
	team.HP += extraHP
	for _, love := range e.Config.Tables["MateLoveLv"] {
		id := love.N("mate")
		if Get(r, Key(1023, id)) == 0 || love.N("lv") != Get(r, Key(7023, id)) || love.N("fight_skill") == 0 {
			continue
		}
		for _, g := range team.Giants {
			if g.Tid == Get(r, Key(8023, id)) {
				team.Skills = append(team.Skills, battle.ExtraSkill{Tid: love.N("fight_skill"), Level: love.N("fight_skill_lv"), GiantTid: g.Tid})
				break
			}
		}
	}
	return nil
}
