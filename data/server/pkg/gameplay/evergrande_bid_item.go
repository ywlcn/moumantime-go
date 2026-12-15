package gameplay

import "shiguang/pkg/storage"

// The item is an explicit live ADD_BID_COUNT_ITEM binding, never a default.
// Only the supplied build's 156107 has verified one-item/one-attempt semantics.
type EvergrandeBidItemRules struct {
	Begin, End, Item int64
}

func (e *Engine) EvergrandeUseBidCountItem(world, unions, actor *storage.Role, count int64) (any, error) {
	bound, err := EvergrandeBoundRules(world)
	if err != nil {
		return nil, err
	}
	rules, err := readPrivate[EvergrandeBidItemRules](world, "evergrande:bid-item-rules:865")
	if err != nil {
		return nil, err
	}
	if rules.Begin != bound.Begin || rules.End != bound.End || rules.Item != 156107 {
		return nil, Deny("evergrande bid item binding unavailable")
	}
	allowance, err := EvergrandeBoundBidQueryRules(world)
	if err != nil {
		return nil, err
	}
	if allowance.Begin != rules.Begin || allowance.End != rules.End {
		return nil, Deny("evergrande bid schedule mismatch")
	}
	if _, err = e.evergrandeCutoffGuild(unions, actor, rules.Begin, rules.End); err != nil {
		return nil, err
	}
	progress, err := readPrivate[EvergrandeBidMemberProgress](actor, "evergrande:bid-progress:865")
	if err != nil {
		return nil, err
	}
	if Get(actor, 1181) != 865 || progress.Begin != rules.Begin || progress.Round < 1 {
		return nil, Deny("evergrande member period state unavailable")
	}
	item := e.Config.Get("Item", rules.Item)
	if item == nil || count < 1 || count > 9007199254740991 || item.N("batch_use_limit") > 0 && count > item.N("batch_use_limit") {
		return nil, Deny("invalid evergrande bid item count")
	}
	current, stamp := Get(actor, 4181), Get(actor, 5181)
	if current < 0 || current > 9007199254740991 || stamp < 0 || stamp > e.Sec() {
		return nil, Deny("invalid evergrande bid count")
	}
	maximum := allowance.DailyCount
	for _, key := range allowance.FundKeys {
		if Get(actor, Key(21063, key)) != 0 {
			maximum += allowance.FundAdd
			break
		}
	}
	if (stamp+28800)/86400 != (e.Sec()+28800)/86400 {
		current = max(current, maximum)
	}
	if current > 9007199254740991-count {
		return nil, Deny("evergrande bid count overflow")
	}
	if err = Spend(actor, rules.Item, count); err != nil {
		return nil, err
	}
	actor.Set(4181, current+count)
	actor.Set(5181, e.Sec())
	return map[string]any{}, nil
}
