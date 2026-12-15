package battle

import "shiguang/pkg/gameconfig"

// Special effects use explicit local team-level rules where the native engine is
// absent. These are compatibility policies, not a reconstruction of native logic.
func (f *fight) specialEffect(side, target int, e gameconfig.Row, lv int64, depth, expires int) {
	v, id := e.A("value"), e.N("tid")
	mod := func(attr, value int64) {
		uid := int64(0)
		if f.currentBuff != nil {
			uid = f.currentBuff.uid
		}
		f.f[target].mods = append(f.f[target].mods, modifier{attr, value, expires, uid})
	}
	heal := func(n int64) {
		if f.f[target].hp <= 0 {
			return
		}
		n = min(f.healing(target, max(0, n)), f.f[target].team.MaxHP-f.f[target].hp)
		f.f[target].hp += n
		f.report.Items = append(f.report.Items, []any{5, id, target, n})
		if n > 0 {
			f.emit(target, 12, depth+1)
		}
	}
	dispel := func(owner int, kind, count int64) {
		for _, b := range append([]*activeBuff(nil), f.f[owner].buffs...) {
			if count <= 0 {
				break
			}
			if !b.removed && (kind == 0 || f.cfg.Get("FightBuff", b.tid).N("type") == kind) {
				f.removeBuff(b)
				count--
			}
		}
	}
	switch e.N("type") {
	case 10: // Selective removal, bounded by the configured count.
		dispel(target, at(v, 0), max(1, at(v, 2)))
	case 12:
		mod(at(v, 0), scale(f.attr(side, at(v, 2)), clamp(curve(v, 3, lv), 0, 100000)))
	case 14:
		keep := f.f[target].mods[:0]
		for _, m := range f.f[target].mods {
			if m.attr != at(v, 0) {
				keep = append(keep, m)
			}
		}
		f.f[target].mods = keep
	case 16, 41, 45: // Individual execution is represented by a proportional team hit.
		n := max(1, int64(len(f.f[target].team.Giants)))
		f.specialDamage(side, target, id, max(1, f.f[target].team.MaxHP*min(n, max(1, at(v, 0)))/n), depth+1)
	case 17, 43: // Cleanse, then replay the documented child effects.
		dispel(target, 2, max(1, at(v, 1)))
	case 18, 19: // Transfer/remove positive states without unbounded re-entry.
		buffs := append([]*activeBuff(nil), f.f[1-target].buffs...)
		left := max(1, at(v, 1))
		for _, b := range buffs {
			if left == 0 {
				break
			}
			if !b.removed && f.cfg.Get("FightBuff", b.tid).N("type") == 1 {
				f.addBuff(target, side, b.tid, b.level, depth+1)
				f.removeBuff(b)
				left--
			}
		}
	case 20, 31, 46:
		heal(scale(f.f[target].team.MaxHP, clamp(curve(v, 0, lv), 0, 1000)))
	case 21:
		for _, raw := range v {
			if ids, ok := raw.([]any); ok {
				for _, x := range ids {
					f.addBuff(target, side, gameconfig.Number(x), lv, depth+1)
				}
			}
		}
	case 22:
		dispel(target, 2, 1)
	case 23, 33: // Referenced hero assists with its configured active skill.
		giant := f.cfg.Get("GiantEffect", at(v, 0))
		if giant != nil {
			f.castTriggered(side, giant.N("fight_skill"), lv, depth+1)
		}
	case 24, 34, 37: // Named state substitutions.
		for _, raw := range v {
			tid := gameconfig.Number(raw)
			if f.cfg.Get("FightBuff", tid) != nil {
				f.addBuff(target, side, tid, lv, depth+1)
			}
		}
	case 25, 27, 29, 36, 55, 59:
		base := f.teamPveAttack(side)
		if at(v, 1) == 123 {
			base = f.f[target].team.MaxHP
		}
		if at(v, 1) == 124 {
			base = f.f[target].hp
		}
		if e.N("type") == 25 {
			base = f.teamPveAttack(side)
			f.specialDamage(side, 1-side, id, scale(base, clamp(curve(v, 1, lv), 0, 10000)), depth+1)
		} else if e.N("type") == 59 {
			heal(scale(base, clamp(curve(v, 2, lv), 0, 1000)))
		} else {
			f.specialDamage(side, target, id, scale(base, clamp(curve(v, 2, lv), 0, 10000)), depth+1)
		}
		if e.N("type") == 55 && f.cfg.Get("FightBuff", at(v, 4)) != nil {
			f.addBuff(target, side, at(v, 4), lv, depth+1)
		}
	case 26:
		// Suppression of the specified summoned/assisting hero uses a bounded hit.
		f.specialDamage(side, target, id, scale(f.teamPveAttack(side), 1000), depth+1)
	case 28, 40:
		dispel(target, 1, max(1, at(v, 0)))
	case 30:
		n := scale(f.f[target].team.MaxHP, clamp(curve(v, 2, lv), 0, 1000)) + scale(f.teamPveAttack(side), clamp(curve(v, 6, lv), 0, 10000))
		f.specialDamage(side, target, id, n, depth+1)
	case 35:
		// Shield-piercing local rule restores surviving shield after applying damage.
		shield := f.f[target].shield
		f.f[target].shield = 0
		f.specialDamage(side, target, id, scale(f.teamPveAttack(side), clamp(curve(v, 0, lv), 0, 10000)), depth+1)
		f.f[target].shield = shield
	case 38:
		dispel(target, 1, max(1, at(v, 0)))
		dispel(target, 2, max(1, at(v, 2)))
	case 39, 42:
		f.specialDamage(side, target, id, scale(f.teamPveAttack(side), clamp(curve(v, 0, lv), 0, 10000)), depth+1)
	case 44:
		mod(104, -clamp(curve(v, 2, lv), 0, 900))
	case 47:
		f.f[target].shield = 0
		f.emit(target, 5, depth+1)
	case 49, 51:
		mod(103, clamp(curve(v, 0, lv), 0, 10000))
		mod(104, clamp(curve(v, 2, lv), 0, 900))
	case 50:
		mod(at(v, 0), curve(v, 2, lv))
	case 53, 56:
		for owner := 0; owner < 2; owner++ {
			dispel(owner, at(v, 0), 256)
		}
	case 57, 58:
		tid := at(v, 0)
		left := clamp(curve(v, 1, lv), 1, 8)
		for n := int64(0); n < left; n++ {
			if f.cfg.Get("FightBuff", tid) != nil {
				f.addBuff(target, side, tid, lv, depth+1)
			} else if f.cfg.Get("FightEffect", tid) != nil {
				f.effect(side, tid, lv, depth+1, expires)
			}
		}
	}
}
