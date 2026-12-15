package gameplay

import (
	"math"
	"shiguang/pkg/storage"
	"sort"
)

// These keys come from the real activity conditionConfig and paramConfig.
// No default fund entitlement or bidding allowance is inferred from payment.
type EvergrandeBidQueryRules struct {
	Begin, End, DailyCount, FundAdd int64
	FundKeys                        []int64
}
type EvergrandeBidMemberProgress struct{ Begin, Round int64 }

func EvergrandeBoundBidQueryRules(world *storage.Role) (EvergrandeBidQueryRules, error) {
	r, err := readPrivate[EvergrandeBidQueryRules](world, "evergrande:bid-query-rules:865")
	if err != nil {
		return r, err
	}
	if r.Begin <= 0 || r.End <= r.Begin || r.DailyCount < 0 || r.FundAdd < 0 || r.DailyCount > 1000000 || r.FundAdd > 1000000 || len(r.FundKeys) == 0 {
		return r, Deny("evergrande bid query rules unavailable")
	}
	for _, key := range r.FundKeys {
		if key <= 0 || key > (9007199254740991-21063)/100000 {
			return r, Deny("invalid evergrande fund condition key")
		}
	}
	return r, nil
}

// EvergrandeUnionBidInfo is a pure projection of the cutoff roster and actual
// period assets. DT8181 is a temporary event quote, not bidding strength.
func (e *Engine) EvergrandeUnionBidInfo(world, unions, actor *storage.Role, roles map[string]*storage.Role) (any, error) {
	rules, err := EvergrandeBoundBidQueryRules(world)
	if err != nil {
		return nil, err
	}
	guild, err := e.evergrandeCutoffGuild(unions, actor, rules.Begin, rules.End)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for id := range guild.Members {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	list := []any{}
	for _, id := range ids {
		member := guild.Members[id]
		r := roles[member.Account]
		if r == nil || r.ID != id || r.Account != member.Account {
			return nil, ErrUnionParticipants
		}
		progress, er := readPrivate[EvergrandeBidMemberProgress](r, "evergrande:bid-progress:865")
		if er != nil {
			return nil, er
		}
		holdings, er := readPrivate[EvergrandeHoldings](r, "evergrande:holdings:865")
		if er != nil {
			return nil, er
		}
		if progress.Begin != rules.Begin || progress.Round < 1 || holdings.Begin != rules.Begin || Get(r, 1181) != 865 {
			return nil, Deny("evergrande member period state unavailable")
		}
		count, stamp := Get(r, 4181), Get(r, 5181)
		if count < 0 || count > 9007199254740991 || stamp < 0 || stamp > e.Sec() {
			return nil, Deny("invalid evergrande bid count")
		}
		maximum := rules.DailyCount
		for _, key := range rules.FundKeys {
			if Get(r, Key(21063, key)) != 0 {
				maximum += rules.FundAdd
				break
			}
		}
		if (stamp+28800)/86400 != (e.Sec()+28800)/86400 {
			count = max(count, maximum)
		}
		total := Get(r, Key(13005, 156103))
		if total < 0 || total > 9007199254740991 {
			return nil, Deny("invalid evergrande assets")
		}
		for _, estate := range holdings.Estates {
			if estate.PurchaseCost < 0 || estate.PurchaseCost > 9007199254740991-total {
				return nil, Deny("invalid evergrande estate cost")
			}
			total += estate.PurchaseCost
		}
		price := int64(0)
		if progress.Round > 1 {
			price = int64(math.Ceil(100 * math.Pow(math.Sqrt(float64(total)), .5)))
		}
		name, _ := r.Attributes["7001"].(string)
		list = append(list, map[string]any{"nickName": name, "price": price, "bidCount": count, "bidCountMax": maximum})
	}
	return map[string]any{"memberBidInfoList": list}, nil
}
