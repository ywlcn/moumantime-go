package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local rules are shared by the scheduler and native activity detail. They are
// compatibility rules, not a claim to recovered live-ops values.
type EvergrandeLocalRules struct{ Duration, DailyCount, LandCount, MemberLimit, InitialCoin int64 }

func (e *Engine) EvergrandeLocalRules() EvergrandeLocalRules {
	get := func(k string, d, lo, hi int64) int64 {
		v := e.Config.Constants.N(k)
		if v < lo || v > hi {
			return d
		}
		return v
	}
	return EvergrandeLocalRules{get("EVERGRANDE_LOCAL_BID_DURATION", 3600, 60, 86400), get("EVERGRANDE_LOCAL_DAILY_BID_COUNT", 5, 1, 100), get("EVERGRANDE_LOCAL_LAND_COUNT", 3, 1, 20), get("EVERGRANDE_LOCAL_MEMBER_LIMIT", 5, 1, 100), get("EVERGRANDE_LOCAL_INITIAL_COIN", 10000, 1, 1000000000)}
}

type evergrandeLocalBid struct {
	Player, Union, Price int64
	Account              string
}
type evergrandeLocalLand struct {
	UID, Config, Name, Index, Winner int64
	Bids                             []evergrandeLocalBid
}
type evergrandeLocalRound struct {
	Index, Begin, End int64
	Settled           bool
	Lands             []evergrandeLocalLand
	Hosted            map[int64]bool
}
type evergrandeLocalAuction struct {
	Begin, End     int64
	Rules          EvergrandeLocalRules
	Rounds         map[int64]*evergrandeLocalRound
	HostingRecords map[int64][]map[string]any
}

// LocalEvergrandeAccounts returns both frozen and current participants. The
// transaction rechecks this set before any settlement or registration writes.
func LocalEvergrandeAccounts(unions *storage.Role) ([]string, error) {
	u, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	s, err := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, registry := range []*UnionRegistry{u, &s.Registry} {
		for _, g := range registry.Guilds {
			for _, m := range g.Members {
				if m.Account != "" {
					set[m.Account] = true
				}
			}
		}
	}
	out := []string{}
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) ensureLocalEvergrande(world, unions, actor *storage.Role, roles map[string]*storage.Role) (*evergrandeLocalAuction, *UnionData, error) {
	if Get(actor, Key(2004, 6000)) == 0 {
		return nil, nil, Deny("evergrande locked")
	}
	begin, end, _ := e.activityPeriod()
	if e.Sec() < begin || e.Sec() >= end {
		return nil, nil, Deny("evergrande outside active period")
	}
	u, err := ReadUnions(unions)
	if err != nil {
		return nil, nil, err
	}
	a, err := readPrivate[*evergrandeLocalAuction](world, "evergrande:local-auction:865")
	if err != nil {
		return nil, nil, err
	}
	// Before replacing a period, settle its committed bids (including refunds).
	if a != nil && a.Begin != begin {
		if err = e.settleLocalEvergrande(a, roles); err != nil {
			return nil, nil, err
		}
	}
	s, err := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
	if err != nil {
		return nil, nil, err
	}
	if a == nil || a.Begin != begin {
		if u.ForRole(actor.ID) == nil {
			return nil, nil, Deny("evergrande union membership required")
		}
		a = &evergrandeLocalAuction{Begin: begin, End: end, Rules: e.EvergrandeLocalRules(), Rounds: map[int64]*evergrandeLocalRound{}}
		s = EvergrandeUnionSnapshot{Begin: begin, LockedAt: e.Sec(), Registry: *u}
		if err = writePrivate(unions, "evergrande:union-snapshot:865", s); err != nil {
			return nil, nil, err
		}
	}
	g := s.Registry.ForRole(actor.ID)
	if g == nil || g.Members[actor.ID].Account != actor.Account {
		return nil, nil, Deny("evergrande cutoff membership required")
	}
	for _, guild := range s.Registry.Guilds {
		for id, m := range guild.Members {
			r := roles[m.Account]
			if r == nil || r.ID != id {
				return nil, nil, ErrUnionParticipants
			}
			p, er := readPrivate[EvergrandeBidMemberProgress](r, "evergrande:bid-progress:865")
			if er != nil {
				return nil, nil, er
			}
			if p.Begin != begin {
				r.Set(1181, 865)
				r.Set(4181, a.Rules.DailyCount)
				r.Set(5181, e.Sec())
				r.Set(Key(13005, 156103), a.Rules.InitialCoin)
				if er = writePrivate(r, "evergrande:bid-progress:865", EvergrandeBidMemberProgress{Begin: begin, Round: 2}); er != nil {
					return nil, nil, er
				}
				if er = writePrivate(r, "evergrande:holdings:865", EvergrandeHoldings{Begin: begin, Estates: []EvergrandeHolding{}}); er != nil {
					return nil, nil, er
				}
			}
		}
	}
	for k, v := range map[string]any{
		"evergrande:rules:865":           EvergrandeHostingRules{ActivityID: 865, Begin: begin, End: end, Limit: a.Rules.MemberLimit},
		"evergrande:bid-query-rules:865": EvergrandeBidQueryRules{Begin: begin, End: end, DailyCount: a.Rules.DailyCount, FundKeys: []int64{865001}},
		"evergrande:bid-item-rules:865":  EvergrandeBidItemRules{Begin: begin, End: end, Item: 156107},
	} {
		if err = writePrivate(world, k, v); err != nil {
			return nil, nil, err
		}
	}
	if err = e.settleLocalEvergrande(a, roles); err != nil {
		return nil, nil, err
	}
	return a, g, nil
}

func (e *Engine) localEvergrandeRound(a *evergrandeLocalAuction) (*evergrandeLocalRound, error) {
	index := (e.Sec()-a.Begin)/a.Rules.Duration + 1
	if r := a.Rounds[index]; r != nil {
		return r, nil
	}
	lands := append([]gameconfig.Row{}, e.Config.Tables["EvergrandeLand"]...)
	names := append([]gameconfig.Row{}, e.Config.Tables["EvergrandeLandName"]...)
	sort.Slice(lands, func(i, j int) bool { return lands[i].N("tid") < lands[j].N("tid") })
	sort.Slice(names, func(i, j int) bool { return names[i].N("tid") < names[j].N("tid") })
	if len(lands) == 0 || len(names) == 0 {
		return nil, Deny("evergrande land configuration unavailable")
	}
	r := &evergrandeLocalRound{Index: index, Begin: a.Begin + (index-1)*a.Rules.Duration, End: min(a.End, a.Begin+index*a.Rules.Duration), Lands: []evergrandeLocalLand{}}
	n := min(a.Rules.LandCount, int64(len(lands)))
	for i := int64(0); i < n; i++ {
		offset := (a.Begin/86400 + index*n + i) % int64(len(lands))
		name := (a.Begin/86400 + index*n + i) % int64(len(names))
		r.Lands = append(r.Lands, evergrandeLocalLand{UID: index*100 + i + 1, Config: lands[offset].N("tid"), Name: names[name].N("tid"), Index: i + 1, Bids: []evergrandeLocalBid{}})
	}
	a.Rounds[index] = r
	return r, nil
}

func (e *Engine) settleLocalEvergrande(a *evergrandeLocalAuction, roles map[string]*storage.Role) error {
	ids := []int64{}
	for id := range a.Rounds {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		r := a.Rounds[id]
		if r.Settled || e.Sec() < r.End {
			continue
		}
		for i := range r.Lands {
			l := &r.Lands[i]
			totals := map[int64]int64{}
			for _, b := range l.Bids {
				if b.Price < 0 || b.Price > 9007199254740991-totals[b.Union] {
					return Deny("invalid evergrande bid total")
				}
				totals[b.Union] += b.Price
			}
			best := int64(-1)
			for uid, total := range totals {
				if total > best || total == best && uid < l.Winner {
					l.Winner = uid
					best = total
				}
			}
			for _, b := range l.Bids {
				actor := roles[b.Account]
				if actor == nil || actor.ID != b.Player {
					return ErrUnionParticipants
				}
				if b.Union != l.Winner {
					count := Get(actor, 4181)
					if count >= 9007199254740991 {
						return Deny("evergrande bid refund overflow")
					}
					actor.Set(4181, count+1)
				}
			}
		}
		r.Settled = true
	}
	return nil
}

func localEvergrandeLandView(l evergrandeLocalLand, union int64) map[string]any {
	members := []any{}
	groups := map[int64][]int64{}
	selected := union
	if l.Winner != 0 {
		selected = l.Winner
	}
	for _, b := range l.Bids {
		groups[b.Union] = append(groups[b.Union], b.Player)
		if b.Union == selected {
			members = append(members, map[string]any{"playerId": b.Player, "bidPrice": b.Price})
		}
	}
	ids := []int64{}
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	unions := []any{}
	for _, id := range ids {
		unions = append(unions, map[string]any{"unionId": id, "bidMemberIds": groups[id]})
	}
	return map[string]any{"landUid": l.UID, "landCfgId": l.Config, "landNameId": l.Name, "landIdx": l.Index, "belongUnion": l.Winner, "unionMemberBidInfo": members, "landUnionBidInfoList": unions}
}
func localEvergrandeRoundView(r *evergrandeLocalRound, union int64) map[string]any {
	lands := []any{}
	players := []int64{}
	seen := map[int64]bool{}
	for _, l := range r.Lands {
		lands = append(lands, localEvergrandeLandView(l, union))
		for _, b := range l.Bids {
			if !seen[b.Player] {
				players = append(players, b.Player)
				seen[b.Player] = true
			}
		}
	}
	return map[string]any{"todayRoundIndex": (r.Begin+28800)%86400/(r.End-r.Begin) + 1, "roundBeginTime": r.Begin, "roundEndTime": r.End, "bidLandInfoList": lands, "randomPlayerId": players}
}

// LocalEvergrandeAuction is called by production request handlers inside the
// shared world/union/participant transaction. Generated lands are never fixtures.
func (e *Engine) LocalEvergrandeAuction(world, unions, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	a, g, err := e.ensureLocalEvergrande(world, unions, actor, roles)
	if err != nil {
		return nil, err
	}
	r, err := e.localEvergrandeRound(a)
	if err != nil {
		return nil, err
	}
	if err = e.localEvergrandeAutoBid(world, unions, a, r, roles); err != nil {
		return nil, err
	}
	var out any
	switch op {
	case "hostingRecord":
		if args.N("activityId") != 865 || args.N("unionId") != g.ID {
			return nil, Deny("evergrande hosting identity mismatch")
		}
		records := a.HostingRecords[actor.ID]
		if records == nil {
			records = []map[string]any{}
		}
		out = map[string]any{"records": records}
	case "getCurBidRoundInfo":
		out = map[string]any{"bidRoundInfo": localEvergrandeRoundView(r, g.ID)}
	case "getLandBidInfo", "playerBid":
		var l *evergrandeLocalLand
		for i := range r.Lands {
			if r.Lands[i].UID == args.N("landUid") {
				l = &r.Lands[i]
				break
			}
		}
		if l == nil {
			return nil, Deny("evergrande land expired or unknown")
		}
		if op == "playerBid" {
			if args.N("activityId") != 865 {
				return nil, Deny("evergrande activity mismatch")
			}
			if Get(actor, 14181) == 2 {
				return nil, Deny("evergrande automatic bidding active")
			}
			count := int64(0)
			for _, b := range l.Bids {
				if b.Player == actor.ID {
					return nil, Deny("already bid on land")
				}
				if b.Union == g.ID {
					count++
				}
			}
			if count >= a.Rules.MemberLimit {
				return nil, Deny("evergrande land member limit")
			}
			left := Get(actor, 4181)
			if (Get(actor, 5181)+28800)/86400 != (e.Sec()+28800)/86400 {
				left = max(left, a.Rules.DailyCount)
			}
			if left <= 0 {
				return nil, Deny("evergrande bid count exhausted")
			}
			total := Get(actor, Key(13005, 156103))
			h, er := readPrivate[EvergrandeHoldings](actor, "evergrande:holdings:865")
			if er != nil {
				return nil, er
			}
			for _, estate := range h.Estates {
				if estate.PurchaseCost < 0 || estate.PurchaseCost > 9007199254740991-total {
					return nil, Deny("invalid evergrande assets")
				}
				total += estate.PurchaseCost
			}
			if total <= 0 || total > 9007199254740991 {
				return nil, Deny("evergrande assets unavailable")
			}
			quote := int64(math.Ceil(100 * math.Pow(math.Sqrt(float64(total)), .5)))
			l.Bids = append(l.Bids, evergrandeLocalBid{Player: actor.ID, Union: g.ID, Price: quote, Account: actor.Account})
			actor.Set(4181, left-1)
			actor.Set(5181, e.Sec())
			out = map[string]any{"landInfo": localEvergrandeLandView(*l, g.ID)}
		} else {
			out = localEvergrandeLandView(*l, g.ID)
		}
	case "getUnionBidHistory", "getPlayerBidHistory":
		rounds := []any{}
		history := []any{}
		ids := []int64{}
		for id := range a.Rounds {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			rr := a.Rounds[id]
			if !rr.Settled {
				continue
			}
			rounds = append(rounds, localEvergrandeRoundView(rr, g.ID))
			for _, l := range rr.Lands {
				sum := int64(0)
				var own *evergrandeLocalBid
				for i, b := range l.Bids {
					if b.Union == g.ID {
						sum += b.Price
					}
					if b.Player == actor.ID {
						own = &l.Bids[i]
					}
				}
				if own != nil {
					history = append(history, map[string]any{"landInfo": localEvergrandeLandView(l, g.ID), "time": rr.End, "todayRoundIndex": localEvergrandeRoundView(rr, g.ID)["todayRoundIndex"], "price": own.Price, "unionPrice": sum})
				}
			}
		}
		if op == "getUnionBidHistory" {
			out = map[string]any{"bidRoundInfoList": rounds}
		} else {
			out = map[string]any{"playerBidHistory": history}
		}
	case "getUnionBidResult":
		uid := args.N("unionId")
		s, er := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
		if er != nil {
			return nil, er
		}
		if s.Registry.Guilds[uid] == nil {
			return nil, Deny("unknown evergrande union")
		}
		lands := []int64{}
		for _, rr := range a.Rounds {
			if rr.Settled {
				for _, l := range rr.Lands {
					if l.Winner == uid {
						lands = append(lands, l.Config)
					}
				}
			}
		}
		sort.Slice(lands, func(i, j int) bool { return lands[i] < lands[j] })
		out = map[string]any{"landCfgIds": lands}
	default:
		return nil, Deny(fmt.Sprintf("unsupported local evergrande operation %s", op))
	}
	if err = writePrivate(world, "evergrande:local-auction:865", a); err != nil {
		return nil, err
	}
	return out, nil
}
