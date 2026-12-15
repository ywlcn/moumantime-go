package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// UnlockDecoration consumes one token. Timed renewals are independent purchases;
// the client request has no business nonce with which to identify retries.
func (e *Engine) UnlockDecoration(r *storage.Role, op string, id int64) error {
	var table string
	var expiry int64
	switch op {
	case "unlockBorder":
		table, expiry = "LeaderBorder", 22003
	case "unlockBubble":
		table, expiry = "LeaderBubble", 23003
	case "unlockBadge":
		table, expiry = "LeaderBadge", 29003
	default:
		return Deny("unknown decoration unlock")
	}
	row := e.Config.Get(table, id)
	if row == nil || row.N("need") != 0 {
		return Deny("decoration token unlock unavailable")
	}
	if len(row.A("skills")) != 0 {
		return e.upgradeBorder(r, row)
	}
	end := Get(r, Key(expiry, id))
	if end == -1 {
		return nil
	}
	var token int64
	for _, value := range row.A("item") {
		candidate := gameconfig.Number(value)
		if Get(r, Key(13005, candidate)) > 0 {
			token = candidate
			break
		}
	}
	item := e.Config.Get("Item", token)
	if token == 0 || item == nil || item.N("duration_time") < 0 {
		return Deny("decoration token missing")
	}
	next := int64(-1)
	if duration := item.N("duration_time"); duration > 0 {
		base := max(end, e.Sec())
		if base < 0 || duration > 9007199254740991-base {
			return Deny("decoration expiry overflow")
		}
		next = base + duration
	}
	if err := Spend(r, token, 1); err != nil {
		return err
	}
	r.Set(Key(expiry, id), next)
	return nil
}

func (e *Engine) upgradeBorder(r *storage.Role, row gameconfig.Row) error {
	id := row.N("tid")
	level := Get(r, Key(30003, id))
	// cfg556 has exactly one ComLv-backed skill per upgradeable border.
	if len(row.A("skills")) != 1 || len(row.A("item")) != 1 || level < 0 {
		return Deny("unsupported border upgrade")
	}
	skill := e.Config.Get("Skill", gameconfig.Number(row.A("skills")[0]))
	xs := e.Config.Get("ComLv", skill.N("upgrade_type")).A("arg1s")
	if len(xs) == 0 || level >= gameconfig.Number(xs[len(xs)-1]) {
		return Deny("border level maximum")
	}
	token := gameconfig.Number(row.A("item")[0])
	if e.Config.Get("Item", token).N("duration_time") != 0 {
		return Deny("timed border skill unavailable")
	}
	if _, err := e.SkillValue(skill.N("tid"), level+1); err != nil {
		return err
	}
	if err := Spend(r, token, 1); err != nil {
		return err
	}
	r.Set(Key(30003, id), level+1)
	r.Set(Key(22003, id), -1)
	return nil
}
