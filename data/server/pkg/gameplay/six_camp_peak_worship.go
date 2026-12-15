package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampPeakWorshipReceipt struct {
	Period, PlayerID, EmperorID int64
	Account                     string
}

func (e *Engine) SixCampPeakWorshipAttributes(actor *storage.Role) ([]any, error) {
	start, _, _ := e.activityPeriod()
	r, err := readPrivate[*SixCampPeakWorshipReceipt](actor, "six-camp-peak:worship")
	if err != nil {
		return nil, err
	}
	if r != nil && (r.PlayerID != actor.ID || r.Account != actor.Account) {
		return nil, fmt.Errorf("peak worship receipt identity mismatch")
	}
	return []any{fmt.Sprint(Key(10147, start*1000)), r != nil && r.Period == start}, nil
}

// Local awards use only the persisted emperor of actually occupied city 1.
// No emperor means no successful worship or reward.
func (e *Engine) SixCampPeakWorship(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	start, _, _ := e.activityPeriod()
	if args.N("activityId") != 815 || Get(actor, Key(2004, 1034)) == 0 || e.Sec() <= start+144*3600+60 {
		return nil, Deny("peak worship unavailable")
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	if roster == nil || roster.Period != start || roster.ImperialSettledAt != start+144*3600 {
		return nil, Deny("peak emperor not settled")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	entry, entered := v.Entered[actor.ID]
	eligible := false
	if g != nil && entered && entry.Account == actor.Account && entry.Union == g.ID {
		for i, c := range roster.Candidates {
			if i >= 12 {
				break
			}
			if c.UnionID == g.ID {
				for _, id := range c.Members {
					if id == actor.ID {
						eligible = true
					}
				}
			}
		}
	}
	if !eligible {
		return nil, Deny("peak participant required")
	}
	receipt, err := readPrivate[*SixCampPeakWorshipReceipt](actor, "six-camp-peak:worship")
	if err != nil {
		return nil, err
	}
	if receipt != nil && (receipt.Account != actor.Account || receipt.PlayerID != actor.ID) {
		return nil, fmt.Errorf("peak worship receipt identity mismatch")
	}
	if receipt != nil && receipt.Period == start {
		return nil, Deny("peak worship already claimed")
	}
	var emperor int64
	for _, r := range roster.Records {
		if r.CityTid == 1 {
			if emperor != 0 {
				return nil, fmt.Errorf("multiple peak emperors")
			}
			emperor = r.PlayerID
		}
	}
	if emperor <= 0 || emperor == actor.ID {
		return nil, Deny("peak emperor unavailable")
	}
	sovereign, exists := v.Entered[emperor]
	if !exists {
		return nil, Deny("peak emperor participant unavailable")
	}
	target := players[sovereign.Account]
	if target == nil || target.ID != emperor || target.Account != sovereign.Account {
		return nil, Deny("peak emperor identity changed; retry")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, specialFixedReward("Worship")); err != nil {
		return nil, err
	}
	if err = e.Grant(target, NewAward(), 101000, specialFixedReward("Worship")); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "six-camp-peak:worship", &SixCampPeakWorshipReceipt{Period: start, PlayerID: actor.ID, EmperorID: emperor, Account: actor.Account}); err != nil {
		return nil, err
	}
	return map[string]any{"worshipPlayerId": emperor, "awardData": award}, nil
}
