package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const chaosExchangeKey = "chaos-journey:exchange:v1"

type ChaosExchangeOffer struct {
	Owner     int64 `json:"ownerId" msgpack:"ownerId"`
	Published int64 `json:"publishTime" msgpack:"publishTime"`
	Offer     int64 `json:"offerItemId" msgpack:"offerItemId"`
	Want      int64 `json:"wantItemId" msgpack:"wantItemId"`
	Completer int64 `json:"completerId" msgpack:"completerId"`
	Completed int64 `json:"completeTime" msgpack:"completeTime"`
}

// Private persistence includes routing fields separately from the public row.
type chaosExchangeEntry struct {
	View          ChaosExchangeOffer
	Account       string
	Guild, Period int64
}
type chaosExchangeBook struct {
	Serial int64
	Offers map[int64]*chaosExchangeEntry
}

func chaosExchangeRead(world *storage.Role) (*chaosExchangeBook, error) {
	b, err := readPrivate[*chaosExchangeBook](world, chaosExchangeKey)
	if b == nil {
		b = &chaosExchangeBook{Offers: map[int64]*chaosExchangeEntry{}}
	}
	if b.Offers == nil {
		b.Offers = map[int64]*chaosExchangeEntry{}
	}
	return b, err
}
func chaosFragment(id int64) bool { return id >= 176075 && id <= 176080 }
func (e *Engine) ChaosExchangeList(world *storage.Role, id int64, account string) ([]ChaosExchangeOffer, error) {
	book, err := chaosExchangeRead(world)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(id)
	p, _, _ := e.activityPeriod()
	rows := []ChaosExchangeOffer{}
	// Own escrow remains recoverable after leaving the guild or crossing a period.
	if own := book.Offers[id]; own != nil && own.Account == account {
		rows = append(rows, own.View)
	}
	if g != nil && g.Members[id].Account == account {
		for other, m := range g.Members {
			if other == id {
				continue
			}
			x := book.Offers[other]
			if x != nil && x.Account == m.Account && x.Guild == g.ID && x.Period == p && x.View.Completer == 0 {
				rows = append(rows, x.View)
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Published < rows[j].Published })
	return rows, nil
}

func (e *Engine) ChaosExchange(world, actor *storage.Role, op string, activity, offer, want, owner, published int64) (any, error) {
	if activity != 818 || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos exchange locked")
	}
	book, err := chaosExchangeRead(world)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	p, _, _ := e.activityPeriod()
	award := NewAward()
	out := map[string]any{}
	own := book.Offers[actor.ID]
	switch op {
	case "exchangeList":
		rows, err := e.ChaosExchangeList(world, actor.ID, actor.Account)
		if err != nil {
			return nil, err
		}
		return map[string]any{"exchangeList": rows}, nil
	case "exchangePublish":
		if g == nil || g.Members[actor.ID].Account != actor.Account || own != nil || !chaosFragment(offer) || !chaosFragment(want) || offer == want {
			return nil, Deny("chaos exchange offer unavailable")
		}
		if len(book.Offers) >= 4096 {
			return nil, Deny("chaos exchange escrow capacity reached")
		}
		if err = Spend(actor, offer, 1); err != nil {
			return nil, err
		}
		serial := e.Sec() * 1000
		if serial <= book.Serial {
			serial = book.Serial + 1
		}
		book.Serial = serial
		x := &chaosExchangeEntry{Account: actor.Account, Guild: g.ID, Period: p, View: ChaosExchangeOffer{Owner: actor.ID, Published: serial, Offer: offer, Want: want}}
		book.Offers[actor.ID] = x
		out["exchangeInfo"] = x.View
	case "exchangeComplete":
		x := book.Offers[owner]
		if g == nil || g.Members[actor.ID].Account != actor.Account || x == nil || owner == actor.ID || x.Period != p || x.Guild != g.ID || g.Members[owner].Account != x.Account || x.View.Published != published || x.View.Want != want || x.View.Completer != 0 {
			return nil, Deny("chaos exchange expired or unavailable")
		}
		if err = Spend(actor, want, 1); err != nil {
			return nil, err
		}
		if err = e.Grant(actor, award, x.View.Offer, 1); err != nil {
			return nil, err
		}
		x.View.Completer = actor.ID
		x.View.Completed = e.Sec() * 1000
		out["awardData"] = award
	case "exchangeCancel", "exchangeClaim":
		if own == nil || own.Account != actor.Account {
			return nil, Deny("chaos own escrow required")
		}
		item := own.View.Offer
		if op == "exchangeCancel" {
			if own.View.Completer != 0 {
				return nil, Deny("completed exchange must be claimed")
			}
		} else {
			if own.View.Completer == 0 {
				return nil, Deny("exchange not completed")
			}
			item = own.View.Want
		}
		if err = e.Grant(actor, award, item, 1); err != nil {
			return nil, err
		}
		delete(book.Offers, actor.ID)
		out["awardData"] = award
	default:
		return nil, Deny("unsupported chaos exchange operation")
	}
	if err = writePrivate(world, chaosExchangeKey, book); err != nil {
		return nil, err
	}
	return out, nil
}

type ChaosExchangePush struct {
	World, Account string
	RoleID         int64
	Engine         *Engine
}

func (n *ChaosExchangePush) SharedAccount() string { return n.World }
func (n *ChaosExchangePush) Refresh(world *storage.Role) (int, any, error) {
	rows, err := n.Engine.ChaosExchangeList(world, n.RoleID, n.Account)
	return 2700076, map[string]any{"activityId": int64(818), "exchangeList": rows}, err
}

func ChaosExchangeRecipients(world, actor *storage.Role, owner int64) (map[string]int64, error) {
	u, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{actor.Account: actor.ID}
	book, err := chaosExchangeRead(world)
	if err != nil {
		return nil, err
	}
	if owner == 0 {
		owner = actor.ID
	}
	oldGuild := int64(0)
	if x := book.Offers[owner]; x != nil {
		oldGuild = x.Guild
	}
	for _, g := range []*UnionData{u.ForRole(actor.ID), u.ForRole(owner), u.Guilds[oldGuild]} {
		if g != nil {
			for id, m := range g.Members {
				out[m.Account] = id
			}
		}
	}
	return out, nil
}
