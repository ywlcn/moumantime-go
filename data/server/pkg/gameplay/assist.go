package gameplay

import (
	"crypto/rand"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func randomBelow(n int64) (int64, error) {
	if n <= 0 {
		return 0, Deny("invalid random range")
	}
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		return 0, err
	}
	return v.Int64(), nil
}
func (e *Engine) AssistDerived(r *storage.Role) error {
	if Get(r, Key(2004, 149)) == 0 {
		return nil
	}
	if Get(r, 1093) == 0 {
		r.Set(1093, 1)
	}
	if Get(r, 17093) == 0 {
		r.Set(17093, 1)
	}
	for _, slot := range e.Config.Tables["AssistSlot"] {
		if slot.N("type") == 0 {
			ok, err := e.Check(r, slot["unlock_con"], 0)
			if err != nil {
				return err
			}
			if ok {
				r.Set(Key(10093, slot.N("tid")), 1)
			}
		}
	}
	for _, name := range e.Config.Tables["AssistName"] {
		id := name.N("tid")
		// Stale FirstMeet flags after appoint/replace block the confirm button.
		if Get(r, Key(30093, id)) > 0 && Get(r, Key(31093, id)) > 0 {
			r.Set(Key(31093, id), 0)
		}
	}
	for _, suit := range e.Config.Tables["AssistSuit"] {
		complete := len(suit.A("assists")) > 0
		for _, raw := range suit.A("assists") {
			complete = complete && Get(r, Key(30093, gameconfig.Number(raw))) > 0
		}
		if complete {
			r.Set(Key(29093, suit.N("tid")), 1)
		}
	}
	return nil
}
func (e *Engine) assistClear(r *storage.Role, slot int64) {
	for _, base := range []int64{3093, 4093, 5093} {
		r.Set(Key(base, slot), 0)
	}
	for _, p := range e.Config.Tables["AssistPropLib"] {
		if p.N("slot") == slot {
			for _, base := range []int64{6093, 7093, 25093} {
				r.Set(Key(base, p.N("tid")), 0)
			}
		}
	}
}
func (e *Engine) assistDismiss(r *storage.Role, slot int64, a *Award) error {
	if e.Config.Get("AssistSlot", slot).N("type") != 1 || Get(r, Key(4093, slot)) == 0 {
		return Deny("candidate not present")
	}
	q := e.Config.Get("AssistQuality", Get(r, Key(3093, slot)))
	if err := e.Grant(r, a, e.Config.Constants.N("ASSIST_DISMISS_AWARD"), q.N("break_count")); err != nil {
		return err
	}
	e.assistClear(r, slot)
	return nil
}
func (e *Engine) Assist(r *storage.Role, op string, arg int64, ids []int64, auto bool) (any, error) {
	if Get(r, Key(2004, 149)) == 0 {
		return nil, Deny("assist locked")
	}
	if err := e.AssistDerived(r); err != nil {
		return nil, err
	}
	a := NewAward()
	learn := e.Config.Get("AssistLearn", Get(r, 1093))
	if learn == nil {
		return nil, Deny("unknown learning level")
	}
	switch op {
	case "peopleChange":
		need := learn.N("need_people")
		if need <= 0 {
			return nil, Deny("invalid selection cost")
		}
		available := Get(r, Key(13005, 100000)) - Get(r, 8093)
		n := available / need
		if n <= 0 {
			return nil, Deny("no unselected population")
		}
		r.Set(8093, Get(r, 8093)+n*need)
		r.Set(28093, Get(r, 28093)+n)
	case "setSelectRate":
		valid := false
		for i, v := range e.Config.Constants.A("ASSIST_AUTO_RATE") {
			if gameconfig.Number(v) == arg && i < len(e.Config.Constants.A("ASSIST_AUTO_NEED_LV")) && Get(r, 1093) >= gameconfig.Number(e.Config.Constants.A("ASSIST_AUTO_NEED_LV")[i]) {
				valid = true
			}
		}
		if !valid {
			return nil, Deny("selection multiplier locked")
		}
		r.Set(17093, arg)
	case "learnLvUp":
		if e.Config.Get("AssistLearn", Get(r, 1093)+1) == nil {
			return nil, Deny("learning max level")
		}
		var count int64
		for _, t := range e.Config.Tables["Tech"] {
			if Get(r, Key(1012, t.N("tid"))) > 0 {
				count++
			}
		}
		if count < learn.N("need_tech_count") {
			return nil, Deny("research count insufficient")
		}
		if err := Spend(r, e.Config.Constants.N("ASSIST_LEARN_LV_COST"), learn.N("need_item_count")); err != nil {
			return nil, err
		}
		r.Set(1093, Get(r, 1093)+1)
	case "dismiss":
		if len(ids) < 1 || len(ids) > 20 {
			return nil, Deny("invalid candidate list")
		}
		seen := map[int64]bool{}
		for _, slot := range ids {
			if seen[slot] {
				return nil, Deny("duplicate candidate")
			}
			seen[slot] = true
			if err := e.assistDismiss(r, slot, a); err != nil {
				return nil, err
			}
		}
		return a, nil
	case "replace":
		if e.Config.Get("AssistSlot", arg).N("type") != 1 || Get(r, Key(4093, arg)) == 0 {
			return nil, Deny("candidate not present")
		}
		name := e.Config.Get("AssistName", Get(r, Key(5093, arg)))
		slot := name.N("slot")
		if Get(r, Key(10093, slot)) == 0 {
			return nil, Deny("advisor position locked")
		}
		if err := e.SettleProduction(r); err != nil {
			return nil, err
		}
		if Get(r, Key(4093, slot)) > 0 {
			q := e.Config.Get("AssistQuality", Get(r, Key(3093, slot)))
			if err := e.Grant(r, a, e.Config.Constants.N("ASSIST_DISMISS_AWARD"), q.N("break_count")); err != nil {
				return nil, err
			}
		}
		for _, base := range []int64{3093, 4093, 5093} {
			r.Set(Key(base, slot), Get(r, Key(base, arg)))
		}
		for i := int64(1); i <= e.Config.Constants.N("ASSIST_PROP_MAX"); i++ {
			for _, base := range []int64{6093, 7093, 25093} {
				r.Set(Key(base, slot*100+i), Get(r, Key(base, arg*100+i)))
			}
		}
		r.Set(Key(30093, name.N("tid")), 1)
		r.Set(Key(31093, name.N("tid")), 0)
		e.assistClear(r, arg)
		return a, e.AssistDerived(r)
	case "nameActive":
		// FirstMeet confirm: single tid, or {} to clear/activate every pending
		// NameCanUnlock (31093) flag. Client stays silent on refusal.
		pending := []int64{}
		if arg == 0 {
			for _, name := range e.Config.Tables["AssistName"] {
				id := name.N("tid")
				if Get(r, Key(31093, id)) > 0 {
					pending = append(pending, id)
				}
			}
			if len(pending) == 0 {
				return []any{}, nil
			}
		} else {
			pending = []int64{arg}
		}
		finished := []any{}
		beforeSuit := map[int64]bool{}
		for _, suit := range e.Config.Tables["AssistSuit"] {
			beforeSuit[suit.N("tid")] = Get(r, Key(29093, suit.N("tid"))) > 0
		}
		if err := e.SettleProduction(r); err != nil {
			return nil, err
		}
		for _, id := range pending {
			name := e.Config.Get("AssistName", id)
			if name == nil || len(name.A("suits")) == 0 {
				return nil, Deny("invalid name activation")
			}
			// Already collected but FirstMeet flag left behind (replace/select).
			if Get(r, Key(30093, id)) > 0 {
				r.Set(Key(31093, id), 0)
				continue
			}
			cost := e.Config.Constants.N("ASSIST_NAME_ACTIVE_COST")
			if Get(r, 28093) < cost {
				return nil, Deny("insufficient selection credits")
			}
			// Unlock by the highest quality tier currently rollable at this learn level.
			qtype := int64(0)
			weights := learn.A("quality_weight")
			for i, raw := range learn.A("quality_group") {
				if i >= len(weights) || gameconfig.Number(weights[i]) <= 0 {
					continue
				}
				q := e.Config.Get("AssistQuality", gameconfig.Number(raw))
				if q != nil && q.N("type") > qtype {
					qtype = q.N("type")
				}
			}
			if qtype == 0 || e.Config.Get("AssistSuit", gameconfig.Number(name.A("suits")[0])).N("type") > qtype {
				return nil, Deny("advisor collection not available")
			}
			r.Set(28093, Get(r, 28093)-cost)
			r.Set(Key(30093, id), 1)
			r.Set(Key(31093, id), 0)
		}
		if err := e.AssistDerived(r); err != nil {
			return nil, err
		}
		for _, suit := range e.Config.Tables["AssistSuit"] {
			id := suit.N("tid")
			if !beforeSuit[id] && Get(r, Key(29093, id)) > 0 {
				finished = append(finished, id)
			}
		}
		return finished, nil
	case "select":
		if arg < 1 || arg > 20 || Get(r, 28093) < arg || (!auto && arg != 1) || (auto && arg != Get(r, 17093)) {
			return nil, Deny("invalid selection count")
		}
		for _, slot := range e.Config.Tables["AssistSlot"] {
			if slot.N("type") == 1 && Get(r, Key(4093, slot.N("tid"))) > 0 {
				return nil, Deny("resolve existing candidates first")
			}
		}
		weights := learn.A("quality_weight")
		qualities := learn.A("quality_group")
		if len(weights) != len(qualities) {
			return nil, Deny("invalid quality pool")
		}
		var total int64
		for _, v := range weights {
			total += gameconfig.Number(v)
		}
		for i := int64(0); i < arg; i++ {
			roll, err := randomBelow(total)
			if err != nil {
				return nil, err
			}
			quality := int64(0)
			for j, w := range weights {
				roll -= gameconfig.Number(w)
				if roll < 0 {
					quality = gameconfig.Number(qualities[j])
					break
				}
			}
			q := e.Config.Get("AssistQuality", quality)
			pool := []gameconfig.Row{}
			for _, name := range e.Config.Tables["AssistName"] {
				if Get(r, Key(10093, name.N("slot"))) == 0 || len(name.A("suits")) == 0 {
					continue
				}
				if e.Config.Get("AssistSuit", gameconfig.Number(name.A("suits")[0])).N("type") == q.N("type") {
					pool = append(pool, name)
				}
			}
			pick, err := randomBelow(int64(len(pool)))
			if err != nil {
				return nil, err
			}
			name := pool[pick]
			slot := 101 + i
			lv := max(1, e.levelByTotal(e.Config.Constants.N("ASSIST_SELECT_LV_EXP"), Get(r, 2093)))
			r.Set(Key(3093, slot), quality)
			r.Set(Key(4093, slot), lv)
			r.Set(Key(5093, slot), name.N("tid"))
			r.Set(Key(31093, name.N("tid")), 1)
			r.Set(Key(18093, quality), 1)
			for n := int64(1); n <= e.Config.Constants.N("ASSIST_PROP_MAX"); n++ {
				p := e.Config.Get("AssistPropLib", name.N("slot")*100+n)
				if p == nil {
					return nil, Deny("missing advisor property")
				}
				rate, err := randomBelow(1001)
				if err != nil {
					return nil, err
				}
				group, key := e.assistGroup(p)
				weights := group.A("weights")
				if len(weights) == 0 || len(weights) != len(group.A(key)) {
					return nil, Deny("invalid advisor target pool")
				}
				var sum int64
				for _, w := range weights {
					if gameconfig.Number(w) < 0 {
						return nil, Deny("invalid advisor target weight")
					}
					sum += gameconfig.Number(w)
				}
				pick, err := randomBelow(sum)
				if err != nil {
					return nil, err
				}
				var index int64
				for j, w := range weights {
					pick -= gameconfig.Number(w)
					if pick < 0 {
						index = int64(j)
						break
					}
				}
				r.Set(Key(6093, slot*100+n), index)
				r.Set(Key(7093, slot*100+n), rate)
				r.Set(Key(25093, slot*100+n), lv >= p.N("need_lv"))
			}
			r.Set(33093, max(Get(r, 33093), quality))
		}
		r.Set(28093, Get(r, 28093)-arg)
		r.Set(9093, Get(r, 9093)+arg)
		r.Set(2093, Get(r, 2093)+arg*e.Config.Constants.N("ASSIST_EXP"))
	default:
		return nil, Deny("unknown assist operation")
	}
	return map[string]any{}, e.AssistDerived(r)
}
