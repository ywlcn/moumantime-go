package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type evergrandeEstate struct {
	ID           int64           `json:"id" msgpack:"id"`
	TID          int64           `json:"tid" msgpack:"tid"`
	PurchaseCost int64           `json:"purchaseCost" msgpack:"purchaseCost"`
	Valuation    int64           `json:"valuation" msgpack:"valuation"`
	ExtraRate    int64           `json:"extraRate" msgpack:"extraRate"`
	Words        map[int64]int64 `json:"words" msgpack:"words"`
	Completion   int64           `json:"beginCompletionRound" msgpack:"beginCompletionRound"`
	Hype         int64           `json:"beginHypeRound" msgpack:"beginHypeRound"`
	Mortgage     int64           `json:"beginMortgageRound" msgpack:"beginMortgageRound"`
}
type evergrandeOption struct {
	Index  int64 `json:"index" msgpack:"index"`
	Quote  int64 `json:"quote" msgpack:"quote"`
	Energy int64 `json:"energy" msgpack:"energy"`
	Hit    int64 `json:"hit" msgpack:"hit"`
}
type evergrandeEvent struct {
	Type         int64              `json:"type" msgpack:"type"`
	Done         int64              `json:"done" msgpack:"done"`
	Nexted       bool               `json:"nexted" msgpack:"nexted"`
	Energy       int64              `json:"energy" msgpack:"energy"`
	CustomerName int64              `json:"customerName" msgpack:"customerName"`
	Estate       *evergrandeEstate  `json:"estate" msgpack:"estate"`
	Options      []evergrandeOption `json:"options" msgpack:"options"`
	Award        *Award             `json:"awardData" msgpack:"awardData"`
}
type evergrandeBusiness struct {
	Begin, Round, Peak, NextID, Welcome, BuffCount, BuffDay, EnergyDay int64
	Estates                                                            []*evergrandeEstate
	Event                                                              *evergrandeEvent
}

func (e *Engine) evergrandeLevel(p *evergrandeBusiness) gameconfig.Row {
	var result gameconfig.Row
	for _, row := range e.Config.Tables["EvergrandeLev"] {
		if row.N("need_assets") <= p.Peak && (result == nil || row.N("tid") > result.N("tid")) {
			result = row
		}
	}
	return result
}
func (e *Engine) evergrandeBusinessDetail(p *evergrandeBusiness, g *UnionData, actor *storage.Role) map[string]any {
	unionID, job := int64(0), int64(0)
	if g != nil && g.Members[actor.ID].Account == actor.Account {
		unionID, job = g.ID, g.Members[actor.ID].Job
	}
	return map[string]any{"locked": true, "estates": p.Estates, "peakAsset": p.Peak, "round": p.Round, "event": p.Event, "buff": int64(0), "endBuff": int64(0), "unionId": unionID, "job": job, "rank": 0, "npc": evergrandeBusinessChoice(evergrandeBusinessCatalog.NPCs, actor.ID, p.Round)}
}
func evergrandeBuffInfo(p *evergrandeBusiness) map[string]any {
	left := int64(0)
	if p.BuffDay == p.Round {
		left = 1
	}
	return map[string]any{"buffActivateCount": p.BuffCount, "buffActivateDay": left, "welcomeCount": p.Welcome}
}

// LocalEvergrandeBusiness operates only on the same durable actor/world transaction as bidding.
func (e *Engine) LocalEvergrandeBusiness(world, unions, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	// Personal management is available without an alliance. Auction registration
	// and its frozen membership remain owned by ensureLocalEvergrande; entering
	// the personal page must not create an empty auction or freeze its roster.
	begin, end, _ := e.activityPeriod()
	if Get(actor, Key(2004, 6000)) == 0 || e.Sec() < begin || e.Sec() >= end {
		return nil, Deny("evergrande business unavailable")
	}
	u, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	a := &evergrandeLocalAuction{Begin: begin, End: end, Rules: e.EvergrandeLocalRules()}
	bid, err := readPrivate[EvergrandeBidMemberProgress](actor, "evergrande:bid-progress:865")
	if err != nil {
		return nil, err
	}
	if bid.Begin != begin {
		actor.Set(1181, 865)
		actor.Set(4181, a.Rules.DailyCount)
		actor.Set(5181, e.Sec())
		actor.Set(Key(13005, 156103), a.Rules.InitialCoin)
	}
	p, err := readPrivate[*evergrandeBusiness](actor, "evergrande:local-business:865")
	if err != nil {
		return nil, err
	}
	if p == nil || p.Begin != a.Begin {
		p = &evergrandeBusiness{Begin: a.Begin, Round: 2, Peak: a.Rules.InitialCoin, NextID: 1, BuffCount: 1, Estates: []*evergrandeEstate{}}
		actor.Set(Key(13005, 156102), 30)
		actor.Set(Key(4005, 156102), e.Sec())
	}
	if err = e.LocalEvergrandeRecoverItem(actor); err != nil {
		return nil, err
	}
	level := e.evergrandeLevel(p)
	if level == nil {
		return nil, Deny("evergrande level configuration unavailable")
	}
	var out any
	switch op {
	case "enter":
		out = map[string]any{"detail": e.evergrandeBusinessDetail(p, g, actor), "buffInfo": evergrandeBuffInfo(p)}
	case "welcome":
		if p.Event != nil {
			return nil, Deny("evergrande event pending")
		}
		if err = Spend(actor, 156102, max(1, level.N("energy"))); err != nil {
			return nil, err
		}
		ev := &evergrandeEvent{Type: 1, Energy: e.Config.Constants.N("EVERGRANDE_DEFAULT_CUSTOMER_ENERGY"), CustomerName: evergrandeBusinessChoice(evergrandeBusinessCatalog.CustomerNames, actor.ID, p.Round), Options: []evergrandeOption{}, Award: NewAward()}
		// Alternate acquisition and sale, keeping unfinished construction in inventory.
		for _, estate := range p.Estates {
			if estate.Completion <= 0 && estate.Hype <= 0 && ((actor.ID+p.Round)%10 != 0 || p.BuffDay == p.Round || int64(len(p.Estates)) >= level.N("estates_max")) {
				ev.Type = 3
				ev.Estate = estate
				break
			}
		}
		if ev.Estate == nil {
			if int64(len(p.Estates)) >= level.N("estates_max") {
				return nil, Deny("evergrande estate capacity")
			}
			rows := []gameconfig.Row{}
			for _, row := range e.Config.Tables["EvergrandeEstate"] {
				if row.N("level") <= level.N("tid") && e.Config.Get("HouseInfo", row.N("tid")) != nil {
					rows = append(rows, row)
				}
			}
			sort.Slice(rows, func(i, j int) bool { return rows[i].N("tid") < rows[j].N("tid") })
			if len(rows) == 0 {
				return nil, Deny("evergrande estate configuration unavailable")
			}
			row := rows[(p.Begin/86400+actor.ID+p.Round)%int64(len(rows))]
			id := row.N("tid")
			location := evergrandeBusinessChoice(evergrandeBusinessCatalog.LocationWords, actor.ID, p.Round)
			if e.Config.Get("HouseInfo", id) == nil || e.Config.Get("EvergrandeWord", evergrandeBusinessCatalog.QualityWord) == nil || e.Config.Get("EvergrandeWord", location) == nil {
				return nil, Deny("evergrande house configuration unavailable")
			}
			value := max(1, row.N("level")) * evergrandeBusinessCatalog.EstateValuePerLevel
			ev.Estate = &evergrandeEstate{ID: p.NextID, TID: id, Valuation: value, Words: map[int64]int64{1: evergrandeBusinessCatalog.QualityWord, 2: location}}
			p.NextID++
		}
		if e.Config.Get("EvergrandeEvent", ev.Type) == nil || e.Config.Get("EvergrandeEventNpc", evergrandeBusinessChoice(evergrandeBusinessCatalog.NPCs, actor.ID, p.Round)) == nil || e.Config.Get("EvergrandeCustomerName", ev.CustomerName) == nil {
			return nil, Deny("evergrande event configuration unavailable")
		}
		for i := int64(0); i < 3; i++ {
			quote := ev.Estate.Valuation * evergrandeBusinessCatalog.BuyQuotePercent[i] / 100
			if ev.Type == 3 {
				quote = ev.Estate.Valuation * evergrandeBusinessCatalog.SellQuotePercent[i] / 100
			}
			ev.Options = append(ev.Options, evergrandeOption{Index: i, Quote: max(1, quote), Energy: 0, Hit: 1000})
		}
		p.Event = ev
		p.Welcome++
		out = map[string]any{"event": ev}
	case "select":
		ev := p.Event
		index := args.N("index")
		if ev == nil || ev.Done != 0 || index < 0 || index >= int64(len(ev.Options)) {
			return nil, Deny("evergrande option unavailable")
		}
		quote := ev.Options[index].Quote
		if ev.Type == 1 {
			if err = Spend(actor, 156103, quote); err != nil {
				return nil, err
			}
			ev.Estate.PurchaseCost = quote
			p.Estates = append(p.Estates, ev.Estate)
		} else {
			found := -1
			for i, v := range p.Estates {
				if v.ID == ev.Estate.ID {
					found = i
					break
				}
			}
			if found < 0 {
				return nil, Deny("evergrande estate no longer owned")
			}
			if err = e.Grant(actor, ev.Award, 156103, quote); err != nil {
				return nil, err
			}
			p.Estates = append(p.Estates[:found], p.Estates[found+1:]...)
		}
		ev.Done = 1
		out = map[string]any{"event": ev}
	case "next":
		if p.Event == nil || p.Event.Done == 0 {
			return nil, Deny("evergrande event unfinished")
		}
		p.Event = nil
		p.Round++
		for _, v := range p.Estates {
			for _, job := range []int64{1, 2} {
				start := v.Completion
				field := "base_completion_day"
				staff := level.A("worker")
				if job == 2 {
					start = v.Hype
					field = "base_hype_day"
					staff = level.A("hype_agent")
				}
				if start <= 0 {
					continue
				}
				days := int64(0)
				for _, word := range v.Words {
					days += e.Config.Get("EvergrandeWord", word).N(field)
				}
				reduce := int64(0)
				if len(staff) > 2 {
					reduce = (gameconfig.Row{"value": staff[2]}).N("value")
				}
				if p.Round >= start+max(1, days-reduce+1) {
					if job == 1 {
						v.Completion = -1
						v.Words[4] = 89
					} else {
						v.Hype = -1
						v.Words[7] = 117
					}
					v.Valuation = v.Valuation * evergrandeBusinessCatalog.CompletedValuePercent / 100
				}
			}
		}
		out = map[string]any{"detail": e.evergrandeBusinessDetail(p, g, actor), "buffInfo": evergrandeBuffInfo(p), "upgradeAwardData": NewAward()}
	case "gowork":
		kind := args.N("type")
		if kind != 1 && kind != 2 {
			return nil, Deny("invalid evergrande work")
		}
		var target *evergrandeEstate
		busy := int64(0)
		for _, v := range p.Estates {
			if v.ID == args.N("id") {
				target = v
			}
			if kind == 1 && v.Completion > 0 || kind == 2 && v.Hype > 0 {
				busy++
			}
		}
		staff := level.A("worker")
		flag := "no_completion"
		if kind == 2 {
			staff = level.A("hype_agent")
			flag = "no_hype"
		}
		if target == nil || len(staff) < 2 || busy >= (gameconfig.Row{"value": staff[1]}).N("value") || target.Completion > 0 || target.Hype > 0 || target.Mortgage != 0 || kind == 1 && target.Completion != 0 || kind == 2 && target.Hype != 0 {
			return nil, Deny("evergrande work unavailable")
		}
		if p.Event != nil && p.Event.Estate != nil && p.Event.Estate.ID == target.ID && p.Event.Done == 0 {
			return nil, Deny("evergrande estate in negotiation")
		}
		for _, word := range target.Words {
			if e.Config.Get("EvergrandeWord", word)[flag] == true {
				return nil, Deny("evergrande word prevents work")
			}
		}
		if kind == 1 {
			target.Completion = p.Round
		} else {
			target.Hype = p.Round
		}
		out = map[string]any{"estate": target}
	case "activateBuff":
		if p.BuffCount <= 0 || p.BuffDay == p.Round {
			return nil, Deny("evergrande buff unavailable")
		}
		p.BuffCount--
		p.BuffDay = p.Round
		out = map[string]any{"buffInfo": evergrandeBuffInfo(p)}
	default:
		return nil, Deny(fmt.Sprintf("unsupported evergrande business operation %s", op))
	}
	holdings := EvergrandeHoldings{Begin: a.Begin, Estates: []EvergrandeHolding{}}
	assets := Get(actor, Key(13005, 156103))
	for _, v := range p.Estates {
		holdings.Estates = append(holdings.Estates, EvergrandeHolding{PurchaseCost: v.PurchaseCost})
		assets += v.PurchaseCost
	}
	p.Peak = max(p.Peak, assets)
	for key, value := range map[string]any{"evergrande:local-business:865": p, "evergrande:holdings:865": holdings, "evergrande:bid-progress:865": EvergrandeBidMemberProgress{Begin: a.Begin, Round: p.Round}} {
		if err = writePrivate(actor, key, value); err != nil {
			return nil, err
		}
	}
	progress, err := e.activityProgress(actor, 865)
	if err != nil {
		return nil, err
	}
	progress.Progress[1] = p.Welcome
	for _, task := range journeyTaskRows(865) {
		progress.Progress[task.ID] = p.Welcome
	}
	if err = writePrivate(actor, "activity:865", progress); err != nil {
		return nil, err
	}
	return out, nil
}
