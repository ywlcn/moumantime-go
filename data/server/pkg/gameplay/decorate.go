package gameplay

import "shiguang/pkg/storage"

func (e *Engine) ChangeLeaderSex(r *storage.Role) error {
	sex := Get(r, 9003)
	if sex != 1 && sex != 2 {
		return Deny("invalid leader sex")
	}
	next := 3 - sex
	selections := map[int64]int64{}
	for _, spec := range []struct {
		table string
		field int64
	}{{"LeaderHead", 4003}, {"LeaderFigure", 3003}} {
		row := e.Config.Get(spec.table, Get(r, spec.field))
		if row == nil {
			return Deny("invalid selected appearance")
		}
		if row.N("sex") == 0 {
			continue
		}
		found := int64(0)
		for _, other := range e.Config.Tables[spec.table] {
			if other.N("sex") == next && other.N("need") == row.N("need") && other.N("param") == row.N("param") {
				if other.N("need") != 1 || Get(r, 1007) < other.N("param") {
					return Deny("paired appearance unavailable")
				}
				found = other.N("tid")
				break
			}
		}
		if found == 0 {
			return Deny("paired appearance missing")
		}
		selections[spec.field] = found
	}
	r.Set(9003, next)
	for field, id := range selections {
		r.Set(field, id)
	}
	return nil
}

func (e *Engine) UseDecoration(r *storage.Role, kind string, id int64) error {
	var table string
	var field, expiry int64
	switch kind {
	case "useHead":
		table, field, expiry = "LeaderHead", 4003, 21003
	case "useBorder":
		table, field, expiry = "LeaderBorder", 5003, 22003
	case "useBubble":
		table, field, expiry = "LeaderBubble", 8003, 23003
	case "useBadge":
		table, field, expiry = "LeaderBadge", 10003, 29003
	case "useTitle":
		table, field, expiry = "LeaderTitle", 6003, 12003
	default:
		return Deny("unknown decoration kind")
	}
	row := e.Config.Get(table, id)
	if row == nil {
		return Deny("unknown decoration")
	}
	if sex := row.N("sex"); sex != 0 && sex != Get(r, 9003) {
		return Deny("decoration sex mismatch")
	}
	unlock := false
	param := row.N("param")
	switch row.N("need") {
	case 0:
		end := Get(r, Key(expiry, id))
		unlock = end == -1 || end >= e.Sec()
	case 1:
		unlock = Get(r, 1007) >= param
	case 2:
		unlock = Get(r, Key(1022, param)) > 0
	case 3:
		unlock = Get(r, Key(1023, param)) > 0
	case 4:
		unlock = e.figureUnlocked(r, param)
	case 5:
		skin := e.Config.Get("GiantSkin", param)
		if skin != nil {
			if skin.N("effect_giant") > 0 {
				unlock = Get(r, Key(27022, skin.N("giant"))) >= skin.N("effect_giant")
			} else {
				unlock = skin.N("need_item") == 0 || Get(r, Key(18022, param)) > 0
			}
		}
	case 6:
		unlock = Get(r, Key(13005, param)) > 0
	case 7:
		skin := e.Config.Get("MateSkin", param)
		unlock = skin != nil && (Get(r, Key(4023, param)) > 0 || e.Config.Get("Mate", skin.N("mate")).N("default_skin") == param)
	}
	if !unlock {
		return Deny("decoration locked or expired")
	}
	r.Set(field, id)
	return nil
}
