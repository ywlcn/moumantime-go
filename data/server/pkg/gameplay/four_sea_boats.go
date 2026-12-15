package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const FourSeaActivityID int64 = 866

// FourSeaBoatRules binds the native detail.boatConfigs to one server schedule.
// UnlockScore is an activity score threshold, never a spend amount.
type FourSeaBoatRules struct {
	Begin, End int64
	Boats      map[int64]FourSeaBoatRule
}

type FourSeaBoatRule struct {
	Type, UnlockScore int64
}

// FourSeaBoatProgress is populated by authoritative exploration settlement.
// Neither a request nor the general inventory can establish the period score.
type FourSeaBoatProgress struct {
	Begin, Integral, Current int64
	Unlocked                 map[int64]bool
}

// FourSeaBoundBoatRules is populated only by verified activity scheduling.
// A player request cannot supply unlock thresholds or create its own period.
func FourSeaBoundBoatRules(world *storage.Role) (FourSeaBoatRules, error) {
	rules, err := readPrivate[FourSeaBoatRules](world, "fourSea:boat-rules:866")
	if err != nil {
		return rules, err
	}
	if rules.Begin <= 0 || rules.End <= rules.Begin || len(rules.Boats) == 0 {
		return rules, Deny("fourSea boat schedule unavailable")
	}
	return rules, nil
}

func (e *Engine) FourSeaBoats(role *storage.Role, rules FourSeaBoatRules, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != FourSeaActivityID || rules.Begin <= 0 || rules.End <= rules.Begin || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(role, Key(2004, 2066)) == 0 {
		return nil, Deny("fourSea boats unavailable")
	}
	boat := args.N("boatId")
	rule, exists := rules.Boats[boat]
	if !exists || boat <= 0 || rule.UnlockScore < 0 || e.Config.Get("FourSeaBoat", rule.Type) == nil || e.Config.Get("FourSeaBoat", boat) == nil {
		return nil, Deny("fourSea boat configuration unavailable")
	}
	p, err := readPrivate[FourSeaBoatProgress](role, "fourSea:boats:866")
	if err != nil {
		return nil, err
	}
	if p.Begin != rules.Begin || p.Integral < 0 {
		return nil, Deny("fourSea period progress unavailable")
	}
	if p.Unlocked == nil {
		p.Unlocked = map[int64]bool{}
	}
	switch op {
	case "unlockBoat":
		if p.Unlocked[boat] {
			return nil, Deny("fourSea boat already unlocked")
		}
		if p.Integral < rule.UnlockScore {
			return nil, Deny("fourSea boat score threshold not met")
		}
		p.Unlocked[boat] = true
	case "selectBoat":
		if !p.Unlocked[boat] {
			return nil, Deny("fourSea boat not unlocked")
		}
		p.Current = boat
	default:
		return nil, Deny("fourSea boat operation unsupported")
	}
	if err := writePrivate(role, "fourSea:boats:866", p); err != nil {
		return nil, err
	}
	role.Set(Key(9125, boat), 1)
	if p.Current > 0 {
		role.Set(10125, p.Current)
	}
	return map[string]any{}, nil
}
