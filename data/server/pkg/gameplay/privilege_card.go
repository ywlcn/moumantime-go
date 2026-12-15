package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// ClaimPrivilegeCard consumes only an existing entitlement. Purchase activation
// is handled by TongBaoRecharge; callers cannot supply their own expiry.
func (e *Engine) ClaimPrivilegeCard(r *storage.Role, kind int64) (*Award, error) {
	if Get(r, Key(2004, 1006)) == 0 {
		return nil, Deny("privilege cards locked")
	}
	now := e.Sec()
	day := (now + 28800) / 86400 // Existing server calendar is UTC+8.
	var claimed int64
	switch kind {
	case 1:
		if Get(r, 1025) < now {
			return nil, Deny("month card expired")
		}
		claimed = 2025
	case 2:
		if Get(r, 4025) <= 0 {
			return nil, Deny("forever card inactive")
		}
		claimed = 3025
	case 7, 8, 9, 10:
		end := Get(r, Key(9025, kind))
		// The client excludes the entire expiry calendar day for week cards.
		if Get(r, Key(2004, 8024)) == 0 || end <= 0 || day >= (end+28800)/86400 {
			return nil, Deny("week card expired or locked")
		}
		claimed = Key(10025, kind)
	default:
		return nil, Deny("invalid privilege card")
	}
	last := Get(r, claimed)
	if last > 0 && (last+28800)/86400 >= day {
		return nil, Deny("card reward already claimed")
	}
	row := e.Config.Get("Privilege", kind)
	ids, counts := row.A("reward_item"), row.A("reward_value")
	if len(ids) == 0 || len(ids) != len(counts) {
		return nil, Deny("missing card rewards")
	}
	award := NewAward()
	for i, raw := range ids {
		if err := e.Grant(r, award, gameconfig.Number(raw), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
	}
	r.Set(claimed, now)
	return award, nil
}
