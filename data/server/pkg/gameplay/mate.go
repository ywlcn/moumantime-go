package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) mateQualityRow(id, quality int64) gameconfig.Row {
	for _, v := range e.Config.Tables["MateQualityEffect"] {
		if v.N("mate") == id && v.N("quality") == quality {
			return v
		}
	}
	return nil
}

func (e *Engine) mateQuality(r *storage.Role, id int64) gameconfig.Row {
	return e.mateQualityRow(id, max(Get(r, Key(5023, id)), e.Config.Get("Item", id).N("quality")))
}
func (e *Engine) mateCount(r *storage.Role) int64 {
	var count int64
	for _, m := range e.Config.Tables["Mate"] {
		if Get(r, Key(1023, m.N("tid"))) > 0 {
			count++
		}
	}
	return count
}

func (e *Engine) MateDerived(r *storage.Role) error {
	// The mate entrance says it opens after five tours. Touring previously
	// granted only land, so existing roles never received the first mate.
	if Get(r, 4066) >= 5 && e.mateCount(r) == 0 && e.Config.Get("Mate", 103000) != nil {
		m := e.Config.Get("Mate", 103000)
		r.Set(Key(1023, 103000), 1)
		r.Set(Key(10023, 103000), 1)
		r.Set(Key(2023, 103000), m.N("init_charm"))
		r.Set(Key(3023, 103000), m.N("default_skin"))
		r.Set(Key(4023, m.N("default_skin")), 1)
	}
	// Story mates stay absent until someone presses unlock. Grant the ones whose
	// task is already satisfied so a later random mate cannot crowd them out.
	// Wallet ticks keep DerivedStamp; re-checking every MateTask on settle is wasted.
	if !derivedFresh(r) {
		for _, t := range e.Config.Tables["MateTask"] {
			id := t.N("tid")
			m := e.Config.Get("Mate", id)
			if m == nil || Get(r, Key(1023, id)) > 0 {
				continue
			}
			if t.N("mod") > 0 && Get(r, Key(2004, t.N("mod"))) == 0 {
				continue
			}
			ok, err := e.Check(r, t["unlock_con"], 0)
			if err != nil || !ok || e.mateQuality(r, id) == nil {
				continue
			}
			r.Set(Key(1023, id), 1)
			r.Set(Key(10023, id), 1)
			r.Set(Key(2023, id), m.N("init_charm"))
			r.Set(Key(3023, id), m.N("default_skin"))
			r.Set(Key(4023, m.N("default_skin")), 1)
		}
	}
	// Official mod 139 waits on mission chapter 11. Private roles often already
	// own mates (tour guarantee / mail) while 139 stays locked, so giveGift and
	// unlock look dead. Open the entrance whenever at least one mate is owned.
	if e.mateCount(r) > 0 && Get(r, Key(2004, 139)) == 0 {
		r.Set(Key(2004, 139), 1)
		r.Set(Key(4004, 139), e.Sec())
	}
	// Module 403 (mate arts) is calendar+age gated on official schedules. Once
	// the mate entrance (139) is open on this private server, unlock arts too so
	// the client upgrade/art buttons are not stuck grey on open-day 1.
	if Get(r, Key(2004, 139)) > 0 && Get(r, Key(2004, 403)) == 0 {
		r.Set(Key(2004, 403), 1)
		r.Set(Key(4004, 403), e.Sec())
	}
	// Module 405 is the 神话情缘 page. Official servers wait for round 13;
	// this calendar often has no channel round length, so the page never
	// appears. Open it for every role that already owns a myth-eligible mate.
	if Get(r, Key(2004, 405)) == 0 {
		for _, love := range e.Config.Tables["MateLove"] {
			if Get(r, Key(1023, love.N("tid"))) > 0 {
				r.Set(Key(2004, 405), 1)
				r.Set(Key(4004, 405), e.Sec())
				break
			}
		}
	}
	charmByType := map[int64]int64{}
	if err := e.assistantFigureEffects(r, func(effect, arg, value int64) error {
		ef := e.Config.Get("Effect", effect)
		if ef.N("prop") == 130 && ef.N("code_range") == 132 {
			charmByType[arg] += value
		}
		return nil
	}); err != nil {
		return err
	}
	for _, m := range e.Config.Tables["Mate"] {
		id := m.N("tid")
		if Get(r, Key(1023, id)) == 0 {
			continue
		}
		// The first love rank is the client's 晋升神话. MateLove.mate_quality
		// is the resulting quality; skin upgrades alone never reach it.
		if loveLv := Get(r, Key(7023, id)); loveLv > 0 {
			if love := e.Config.Get("MateLove", id); love != nil && e.mateQualityRow(id, love.N("mate_quality")) != nil {
				r.Set(Key(5023, id), max(Get(r, Key(5023, id)), love.N("mate_quality")))
			}
		}
		q := e.mateQuality(r, id)
		if q == nil {
			return Deny("missing mate quality")
		}
		r.Set(Key(5023, id), q.N("quality"))
		extra := charmByType[m.N("soldier_type")]
		r.Set(Key(94099, id), extra)
		r.Set(Key(12023, id), e.levelByTotal(q.N("level_config"), Get(r, Key(2023, id))+extra))
	}
	return nil
}
func (e *Engine) grantMateReward(r *storage.Role, a *Award, id, n int64) error {
	m := e.Config.Get("Mate", id)
	if m == nil || n < 1 || n > 1000000000 {
		return Deny("invalid mate reward")
	}
	if Get(r, Key(1023, id)) == 0 {
		if err := e.unlockMate(r, id); err != nil {
			return err
		}
		a.IDs = append(a.IDs, Key(1023, id))
		a.Counts = append(a.Counts, 1)
		n--
	}
	if n == 0 {
		return nil
	}
	charm := e.Config.Constants.N("TOUR_MATE_ADD_CHARM")
	if charm <= 0 {
		return nil
	}
	cur := Get(r, Key(2023, id))
	if n > (9007199254740991-cur)/charm {
		return Deny("charm overflow")
	}
	r.Set(Key(2023, id), cur+charm*n)
	return e.MateDerived(r)
}

func (e *Engine) unlockMate(r *storage.Role, id int64) error {
	m := e.Config.Get("Mate", id)
	if m == nil {
		return Deny("unknown mate")
	}
	if Get(r, Key(1023, id)) > 0 {
		return Deny("mate already unlocked")
	}
	r.Set(Key(1023, id), 1)
	r.Set(Key(10023, id), 1)
	r.Set(Key(2023, id), m.N("init_charm"))
	r.Set(Key(3023, id), m.N("default_skin"))
	r.Set(Key(4023, m.N("default_skin")), 1)
	return e.MateDerived(r)
}
func (e *Engine) Mate(r *storage.Role, op string, id, arg, count int64) (any, error) {
	// Module 139 opens the mate entrance (five tours / chapter gate).
	// Module 403 is the later 知己技艺 calendar unlock — only arts need it.
	if op != "releaseRecord" && Get(r, Key(2004, 139)) == 0 {
		return nil, Deny("mate locked")
	}
	if op == "upgradeArt" && Get(r, Key(2004, 403)) == 0 {
		return nil, Deny("mate arts locked")
	}
	a := NewAward()
	if op == "releaseRecord" {
		ids := []int64{}
		for _, m := range e.Config.Tables["Mate"] {
			if Get(r, Key(1023, m.N("tid"))) > 0 {
				ids = append(ids, m.N("tid"))
			}
		}
		return map[string]any{"unlockMateIds": ids}, nil
	}
	if op == "unlock" {
		t := e.Config.Get("MateTask", id)
		if t == nil {
			return nil, Deny("mate requires other source")
		}
		if t.N("mod") > 0 && Get(r, Key(2004, t.N("mod"))) == 0 {
			return nil, Deny("mate source locked")
		}
		if err := e.Require(r, t["unlock_con"], 0); err != nil {
			return nil, err
		}
		return map[string]any{}, e.unlockMate(r, id)
	}
	if op == "unlockByItem" {
		for _, v := range e.Config.Tables["MateExchange"] {
			if v.N("mate") == id && v.N("cost_item") == arg {
				if err := Spend(r, arg, v.N("cost_count")); err != nil {
					return nil, err
				}
				if err := e.unlockMate(r, id); err != nil {
					return nil, err
				}
				r.Set(Key(2023, id), Get(r, Key(2023, id))+v.N("charm_value"))
				return map[string]any{}, e.MateDerived(r)
			}
		}
		return nil, Deny("invalid mate exchange")
	}
	if op == "setSkin" || op == "upgradeSkin" {
		s := e.Config.Get("MateSkin", id)
		mate := s.N("mate")
		if s == nil || Get(r, Key(1023, mate)) == 0 {
			return nil, Deny("mate not owned")
		}
		if op == "setSkin" {
			if Get(r, Key(4023, id)) == 0 {
				return nil, Deny("skin not owned")
			}
			r.Set(Key(3023, mate), id)
			return map[string]any{}, nil
		}
		if s.N("need_item") == 0 || s.N("need_count") <= 0 {
			return nil, Deny("default skin cannot upgrade")
		}
		if Get(r, Key(4023, id)) >= 100000 {
			return nil, Deny("skin level limit")
		}
		if err := Spend(r, s.N("need_item"), s.N("need_count")); err != nil {
			return nil, err
		}
		lv := Get(r, Key(4023, id)) + 1
		r.Set(Key(4023, id), lv)
		if lv >= s.N("up_quality_lv") {
			r.Set(Key(5023, mate), max(Get(r, Key(5023, mate)), s.N("mate_quality")))
			if s.B("is_rare") {
				r.Set(Key(6023, mate), 1)
			}
		}
		if s.N("get_wine") > 0 {
			n, err := e.CurveValue(s.N("get_wine_count_cfg"), lv)
			if err != nil {
				return nil, err
			}
			if err := e.Grant(r, a, s.N("get_wine"), n); err != nil {
				return nil, err
			}
			r.Set(Key(9023, id), lv)
		}
		return map[string]any{"award": a}, e.MateDerived(r)
	}
	m := e.Config.Get("Mate", id)
	if m == nil || Get(r, Key(1023, id)) == 0 {
		return nil, Deny("mate not owned")
	}
	switch op {
	case "giveGift":
		if count < 1 || count > 1000000 {
			return nil, Deny("invalid gift count")
		}
		value := int64(0)
		for i, v := range e.Config.Constants.A("MATE_GIFT") {
			if gameconfig.Number(v) == arg && i < len(e.Config.Constants.A("MATE_GIFT_CHARM")) {
				value = gameconfig.Number(e.Config.Constants.A("MATE_GIFT_CHARM")[i])
			}
		}
		if value <= 0 {
			return nil, Deny("invalid mate gift")
		}
		if err := Spend(r, arg, count); err != nil {
			return nil, err
		}
		if Get(r, Key(2023, id)) > 9007199254740991-value*count {
			return nil, Deny("charm overflow")
		}
		r.Set(Key(2023, id), Get(r, Key(2023, id))+value*count)
		r.Set(11023, Get(r, 11023)+count)
		r.Set(19023, Get(r, 19023)+count)
		// Only this mate's charm level can move. Full MateDerived rescans every
		// mate and assistant figure on each gift and dominated CPU at ~5 gifts/s.
		q := e.mateQuality(r, id)
		if q == nil {
			return nil, Deny("missing mate quality")
		}
		r.Set(Key(12023, id), e.levelByTotal(q.N("level_config"), Get(r, Key(2023, id))+Get(r, Key(94099, id))))
		return map[string]any{}, nil
	case "upgradeLove":
		var next gameconfig.Row
		var current gameconfig.Row
		for _, v := range e.Config.Tables["MateLoveLv"] {
			if v.N("mate") == id && v.N("lv") == Get(r, Key(7023, id)) {
				current = v
			}
			if v.N("mate") == id && v.N("lv") == Get(r, Key(7023, id))+1 {
				next = v
			}
		}
		if next == nil || current == nil {
			return nil, Deny("mate love max level")
		}
		for _, con := range current.A("upgrade_con") {
			if err := e.Require(r, con, 0); err != nil {
				return nil, err
			}
		}
		r.Set(Key(7023, id), next.N("lv"))
	case "loveGiant":
		if Get(r, Key(7023, id)) == 0 {
			return nil, Deny("mate love locked")
		}
		if arg != 0 && (e.Config.Get("Giant", arg) == nil || Get(r, Key(1022, arg)) == 0) {
			return nil, Deny("giant not owned")
		}
		if arg != 0 && Get(r, Key(18023, arg)) != 0 && Get(r, Key(18023, arg)) != id {
			return nil, Deny("giant already linked")
		}
		if old := Get(r, Key(8023, id)); old != 0 {
			r.Set(Key(18023, old), 0)
		}
		r.Set(Key(8023, id), arg)
		if arg != 0 {
			r.Set(Key(18023, arg), id)
		}
	case "upgradeArt":
		if arg < 0 || arg >= int64(len(m.A("art_skill"))) {
			return nil, Deny("invalid mate art")
		}
		art := e.Config.Get("MateArtSkill", gameconfig.Number(m.A("art_skill")[arg]))
		key := Key(15023, id*10+arg)
		lv := Get(r, key)
		if lv >= art.N("max_level") {
			return nil, Deny("mate art max level")
		}
		cost, err := e.CurveValue(art.N("level_config"), lv)
		if err != nil {
			return nil, err
		}
		if cost < 0 || Get(r, Key(14023, id)) < cost {
			return nil, Deny("insufficient mate art experience")
		}
		if err := e.SettleProduction(r); err != nil {
			return nil, err
		}
		r.Set(Key(14023, id), Get(r, Key(14023, id))-cost)
		r.Set(key, lv+1)
		r.Set(16023, Get(r, 16023)+1)
	default:
		return nil, Deny("unknown mate operation")
	}
	return map[string]any{}, e.MateDerived(r)
}
