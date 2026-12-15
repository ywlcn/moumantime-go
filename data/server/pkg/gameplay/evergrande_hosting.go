package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const EvergrandeActivityID int64 = 865

// EvergrandeHostingRules must come from the activity's bound server schedule.
// The client carries EVERGRANDE_HOSTING_LIMIT in live activity params; cfg556
// does not provide a universal default. No rule means no hosted bidding rights.
type EvergrandeHostingRules struct {
	ActivityID, Begin, End, Limit int64
}

// EvergrandeUnionSnapshot is captured by the activity scheduler at the verified
// membership cutoff. GameRule 130 binds this activity to that list, not today's
// guild membership. Hosting never manufactures a snapshot from a request.
type EvergrandeUnionSnapshot struct {
	Begin, LockedAt int64
	Registry        UnionRegistry
}

type evergrandeHostingState struct {
	Begin  int64
	States map[int64]int64
}

type EvergrandeHostingInfo struct {
	PlayerID int64 `json:"playerId" msgpack:"playerId"`
	Money    int64 `json:"money" msgpack:"money"`
	State    int64 `json:"state" msgpack:"state"`
}

// EvergrandeHolding preserves the one estate field used by the native hosting
// list. Only committed server-owned estates contribute to displayed property.
type EvergrandeHolding struct {
	PurchaseCost int64 `json:"purchaseCost"`
}

type EvergrandeHoldings struct {
	Begin   int64               `json:"begin"`
	Estates []EvergrandeHolding `json:"estates"`
}

// EvergrandeHosting implements the native apply/approve/cancel state machine.
// Caller must transact world, the authoritative union registry, and every role
// in participants together. It does not bid, transfer assets, or fabricate a
// hosting execution history. Missing operations return an explicit refusal.
func (e *Engine) EvergrandeHosting(world, unions, actor *storage.Role, participants map[string]*storage.Role, rules EvergrandeHostingRules, op string, args gameconfig.Row) (any, error) {
	if rules.ActivityID != EvergrandeActivityID || rules.Begin <= 0 || rules.End <= rules.Begin || rules.Limit < 1 || rules.Limit > 100 || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 6000)) == 0 {
		return nil, Deny("evergrande hosting unavailable")
	}
	if args.N("activityId") != rules.ActivityID {
		return nil, Deny("evergrande activity mismatch")
	}
	snapshot, err := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
	if err != nil {
		return nil, err
	}
	if snapshot.Begin != rules.Begin || snapshot.LockedAt < rules.Begin || snapshot.LockedAt > e.Sec() || snapshot.LockedAt >= rules.End {
		return nil, Deny("evergrande membership cutoff snapshot unavailable")
	}
	g := snapshot.Registry.ForRole(actor.ID)
	if g == nil || g.Members[actor.ID].Account != actor.Account || g.ID != args.N("unionId") {
		return nil, Deny("evergrande cutoff union membership required")
	}
	key := fmt.Sprintf("evergrande:hosting:%d:%d", rules.ActivityID, g.ID)
	p, err := readPrivate[evergrandeHostingState](world, key)
	if err != nil {
		return nil, err
	}
	if p.Begin != rules.Begin {
		p = evergrandeHostingState{Begin: rules.Begin}
	}
	if p.States == nil {
		p.States = map[int64]int64{}
	}
	// Only members in the cutoff list may own a slot. Current guild changes must
	// not change this activity's ownership. All participant assets are real roles.
	for id := range p.States {
		if _, exists := g.Members[id]; !exists {
			delete(p.States, id)
		}
	}
	for _, member := range g.Members {
		r := participants[member.Account]
		if r == nil || r.ID != member.ID || r.Account != member.Account {
			return nil, ErrUnionParticipants
		}
	}
	if op == "modifyHosting" {
		id, operation, old := args.N("memberId"), args.N("type"), args.N("oldState")
		member, exists := g.Members[id]
		if !exists || old < 0 || old > 2 || p.States[id] != old {
			return nil, Deny("evergrande hosting state changed")
		}
		manager := g.Members[actor.ID].Job == 1 || g.Members[actor.ID].Job == 6
		switch operation {
		case 1:
			if id != actor.ID || old != 0 {
				return nil, Deny("only self may apply for hosting")
			}
			p.States[id] = 1
		case 2:
			if !manager || old != 1 {
				return nil, Deny("hosting approval requires union manager and application")
			}
			count := int64(0)
			for _, s := range p.States {
				if s == 2 {
					count++
				}
			}
			if count >= rules.Limit {
				return nil, Deny("evergrande hosting capacity reached")
			}
			p.States[id] = 2
		case 3:
			if old == 0 || id != actor.ID && !manager {
				return nil, Deny("hosting cancellation denied")
			}
			delete(p.States, id)
		default:
			return nil, Deny("invalid hosting operation")
		}
		participants[member.Account].Set(14181, p.States[id])
	} else if op != "hostingInfos" {
		return nil, Deny("evergrande operation not implemented")
	}
	infos := []EvergrandeHostingInfo{}
	for id, state := range p.States {
		member := g.Members[id]
		r := participants[member.Account]
		property := Get(r, Key(13005, 156103))
		if property < 0 || property > 9007199254740991 {
			return nil, Deny("invalid evergrande property")
		}
		holdings, er := readPrivate[EvergrandeHoldings](r, "evergrande:holdings:865")
		if er != nil {
			return nil, er
		}
		if len(holdings.Estates) > 0 && holdings.Begin != rules.Begin {
			return nil, Deny("evergrande estate period unavailable")
		}
		for _, estate := range holdings.Estates {
			if estate.PurchaseCost < 0 || property > 9007199254740991-estate.PurchaseCost {
				return nil, Deny("invalid evergrande property")
			}
			property += estate.PurchaseCost
		}
		if property < 0 {
			return nil, Deny("invalid evergrande property")
		}
		infos = append(infos, EvergrandeHostingInfo{PlayerID: id, Money: property, State: state})
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].PlayerID < infos[j].PlayerID })
	if err = writePrivate(world, key, p); err != nil {
		return nil, err
	}
	for _, member := range g.Members {
		participants[member.Account].Set(14181, p.States[member.ID])
	}
	return map[string]any{"infos": infos}, nil
}
