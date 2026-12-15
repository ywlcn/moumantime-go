package battle

import "shiguang/pkg/gameconfig"

type activeBuff struct {
	uid, tid, level, count       int64
	owner, source, expires, last int
	busy, removed                bool
}

func (f *fight) castTriggered(side int, id, lv int64, depth int) {
	if depth > 12 || f.budget <= 0 {
		return
	}
	f.budget--
	row := f.cfg.Get("FightSkill", id)
	if row == nil {
		return
	}
	if f.teamPveIgnoredStrategy(side, id) {
		return
	}
	old := f.skillType
	f.skillType = row.N("type")
	defer func() { f.skillType = old }()
	f.emit(side, 13, depth+1)
	f.emit(1-side, 14, depth+1)
	if row.B("sync_client") {
		f.report.Items = append(f.report.Items, []any{1, side, 1 - side, id, 0})
	}
	for _, effect := range row.A("effect_list") {
		f.effect(side, gameconfig.Number(effect), lv, depth+1, 0)
	}
	f.emit(side, 15, depth+1)
	f.emit(1-side, 16, depth+1)
}

func (f *fight) addBuff(owner, source int, id, lv int64, depth int) {
	if depth > 12 || f.budget <= 0 || len(f.f[owner].buffs) >= 256 {
		return
	}
	row := f.cfg.Get("FightBuff", id)
	if row == nil {
		return
	}
	if row.N("type") == 2 && f.hasState(owner, 6) {
		return
	}
	f.nextBuff++
	end := 0
	if row.N("round") > 0 {
		end = f.round + int(row.N("round")) - 1
	}
	b := &activeBuff{uid: f.nextBuff, tid: id, level: lv, owner: owner, source: source, expires: end, last: -10000}
	f.f[owner].buffs = append(f.f[owner].buffs, b)
	if row.B("sync_client") {
		f.report.Items = append(f.report.Items, []any{6, owner, id, lv, max(1, row.N("round")), b.uid})
	}
	if row.N("trigger") == 0 {
		f.activate(b, depth+1)
	}
}
func (f *fight) activate(b *activeBuff, depth int) {
	if b.busy || b.removed || depth > 12 || f.budget <= 0 {
		return
	}
	f.budget--
	row := f.cfg.Get("FightBuff", b.tid)
	limit := row.N("trigger_count")
	if limit > 0 && b.count >= limit {
		return
	}
	b.busy = true
	defer func() { b.busy = false }()
	b.count++
	b.last = f.round
	previous := f.currentBuff
	f.currentBuff = b
	defer func() { f.currentBuff = previous }()
	for _, id := range row.A("effect_list") {
		f.effect(b.owner, gameconfig.Number(id), b.level, depth+1, b.expires)
	}
	if row.N("del_trigger") == 7 || (limit > 0 && b.count >= limit && !(f.teamPve && row.B("not_del"))) {
		f.removeBuff(b)
	}
}
func (f *fight) emit(side, event, depth int) {
	if depth > 12 || f.budget <= 0 {
		return
	}
	for _, b := range append([]*activeBuff(nil), f.f[side].buffs...) {
		if b.removed || b.busy || (b.expires > 0 && b.expires < f.round) {
			continue
		}
		row := f.cfg.Get("FightBuff", b.tid)
		if row.N("del_trigger") == int64(event) && event != 7 && f.condition(side, row.N("del_condition"), row.A("del_condition_value"), b.level) {
			f.removeBuff(b)
			continue
		}
		if row.N("trigger") == int64(event) && f.round-b.last >= int(row.N("trigger_cd")) && f.condition(side, row.N("trigger_condition"), row.A("trigger_condition_value"), b.level) {
			f.activate(b, depth+1)
		}
	}
}
func (f *fight) condition(side int, kind int64, v []any, lv int64) bool {
	who := side
	if at(v, 0) == 2 {
		who = 1 - side
	}
	threshold := curve(v, 1, lv)
	switch kind {
	case 0:
		return true
	case 1:
		return f.f[who].hp*1000/f.f[who].team.MaxHP < threshold
	case 2:
		return f.f[who].hp*1000/f.f[who].team.MaxHP > threshold
	case 3:
		return int64(len(f.f[who].team.Giants)) < threshold
	case 4:
		return f.attr(who, at(v, 1)) > at(v, 2)
	case 5:
		return int64(f.round) < at(v, 0)
	case 6:
		return int64(f.round) > at(v, 0)
	case 7:
		for _, b := range f.f[who].buffs {
			if !b.removed && f.cfg.Get("FightBuff", b.tid).N("dot_type") > 0 {
				return true
			}
		}
		return false
	case 8:
		return f.skillType == at(v, 0)
	case 9:
		return f.rng.Int63n(1000) < clamp(curve(v, 0, lv), 0, 1000)
	case 11:
		return f.attr(who, at(v, 1)) < at(v, 2)
	case 12:
		return f.f[who].team.Leadership > threshold
	case 13:
		return f.attacks[who] >= max(1, threshold)
	case 18:
		var n int64
		for _, b := range f.f[side].buffs {
			if !b.removed && b.tid == at(v, 0) {
				n++
			}
		}
		return n >= at(v, 1)
	case 22:
		return f.attr(who, 127) < threshold
	default:
		return false
	}
}
func (f *fight) hasState(side int, state int64) bool {
	for _, b := range f.f[side].buffs {
		if b.removed || (b.expires > 0 && b.expires < f.round) {
			continue
		}
		for _, v := range f.cfg.Get("FightBuff", b.tid).A("state_list") {
			if gameconfig.Number(v) == state {
				return true
			}
		}
	}
	return false
}
func (f *fight) removeBuff(b *activeBuff) {
	if b.removed {
		return
	}
	b.removed = true
	for side := 0; side < 2; side++ {
		mods := f.f[side].mods[:0]
		for _, m := range f.f[side].mods {
			if m.buff != b.uid {
				mods = append(mods, m)
			}
		}
		f.f[side].mods = mods
	}
	if f.cfg.Get("FightBuff", b.tid).B("sync_client") {
		f.report.Items = append(f.report.Items, []any{7, b.owner, b.tid, 0, b.uid})
	}
}
func (f *fight) expireBuffs() {
	for side := 0; side < 2; side++ {
		for _, b := range f.f[side].buffs {
			if !b.removed && b.expires > 0 {
				remaining := b.expires - f.round
				if remaining <= 0 {
					f.removeBuff(b)
				} else if f.cfg.Get("FightBuff", b.tid).B("sync_client") {
					f.report.Items = append(f.report.Items, []any{7, side, b.tid, remaining, b.uid})
				}
			}
		}
		live := f.f[side].buffs[:0]
		for _, b := range f.f[side].buffs {
			if !b.removed {
				live = append(live, b)
			}
		}
		f.f[side].buffs = live
	}
}
func (f *fight) damage(target int, id, n int64, depth int) {
	if f.f[target].hp <= 0 || f.hasState(target, 8) {
		return
	}
	absorbed := min(n, f.f[target].shield)
	f.f[target].shield -= absorbed
	n -= absorbed
	if absorbed > 0 && f.f[target].shield == 0 {
		f.emit(target, 5, depth+1)
	}
	if n >= f.f[target].hp {
		for _, b := range f.f[target].buffs {
			if b.removed || b.busy {
				continue
			}
			row := f.cfg.Get("FightBuff", b.tid)
			if row.N("trigger") == 11 && f.condition(target, row.N("trigger_condition"), row.A("trigger_condition_value"), b.level) {
				n = max(0, f.f[target].hp-1)
				f.activate(b, depth+1)
				break
			}
		}
	}
	n = min(f.f[target].hp, max(0, n))
	f.f[target].hp -= n
	if f.f[target].team.BossTid != 0 {
		f.bossDamage += n
	}
	f.report.Items = append(f.report.Items, []any{3, id, target, n, false, 0, false}, []any{4, target})
	if n > 0 {
		f.emit(target, 6, depth+1)
	}
	if f.f[target].hp == 0 {
		f.emit(target, 8, depth+1)
	}
}
