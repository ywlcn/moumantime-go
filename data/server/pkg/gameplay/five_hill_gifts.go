package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const FiveHillActivityID int64 = 863
const fiveHillGiftKey = "five-hill:gifts:863"

// FiveHillGifts requires an authoritative period, frozen roster and native
// activity parameters. No request installs a default map or reward definition.
type FiveHillGifts struct {
	Begin, End, ShowEnd, Server int64
	EnergyItem, EnergyCount     int64
	Members                     map[int64]FiveHillGiftMember
	Offers                      map[int64]bool // native gift mall ID -> daily purchase limit
	Purchases                   []FiveHillGiftPurchase
	Synced                      map[string]int64
}
type FiveHillGiftMember struct {
	Account string
	Union   int64
}
type FiveHillGiftPurchase struct{ PlayerID, Union, MallID int64 }
type fiveHillGiftClaims struct {
	Begin int64
	Used  map[int64]bool
}

func (e *Engine) fiveHillGifts(w, r *storage.Role) (FiveHillGifts, error) {
	p, err := readPrivate[FiveHillGifts](w, fiveHillGiftKey)
	if err != nil {
		return p, err
	}
	if Get(r, Key(2004, 5037)) == 0 || p.Begin <= 0 || p.End <= p.Begin || p.ShowEnd < p.End || e.Sec() < p.Begin || e.Sec() >= p.ShowEnd || p.Server <= 0 || Get(r, 1061) != p.Server || p.EnergyCount <= 0 || p.EnergyCount > 9007199254740991 || e.Config.Get("Item", p.EnergyItem) == nil {
		return p, Deny("five hill gift configuration unavailable")
	}
	m, ok := p.Members[r.ID]
	if !ok || m.Account != r.Account || m.Union <= 0 {
		return p, Deny("five hill locked union required")
	}
	for _, v := range p.Purchases {
		buyer, ok := p.Members[v.PlayerID]
		if !ok || buyer.Union != v.Union || buyer.Union <= 0 {
			return p, Deny("invalid five hill purchase roster")
		}
		if _, ok = p.Offers[v.MallID]; !ok {
			return p, Deny("invalid five hill gift product")
		}
	}
	return p, nil
}

// FiveHillSyncGiftPurchases must run in the same world+buyer transaction as a
// successful native gift purchase. Only persisted server-owned purchase counts
// are observed: the client cannot supply a buyer, count, gift or receipt.
func (e *Engine) FiveHillSyncGiftPurchases(w, r *storage.Role) error {
	p, err := e.fiveHillGifts(w, r)
	if err != nil {
		return err
	}
	if e.Sec() >= p.End {
		return Deny("five hill purchases closed")
	}
	a, err := readPrivate[*ActivityProgress](r, "activity:863")
	if err != nil {
		return err
	}
	m := p.Members[r.ID]
	if a == nil || a.Period != p.Begin || !a.Joined || a.Union != m.Union {
		return Deny("five hill paid purchase period unavailable")
	}
	if p.Synced == nil {
		p.Synced = map[string]int64{}
	}
	ids := make([]int64, 0, len(p.Offers))
	for id := range p.Offers {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		key := strconv.FormatInt(id, 10)
		if p.Offers[id] {
			key = fmt.Sprintf("%d:%d", id, (e.Sec()+28800)/86400)
		}
		receipt := fmt.Sprintf("%d/%s", r.ID, key)
		n, old := a.Buys[key], p.Synced[receipt]
		if old < 0 || n < old || n < 0 || n-old > 1000 || len(p.Purchases)+int(n-old) > 10000 {
			return Deny("invalid five hill purchase count")
		}
		for i := old; i < n; i++ {
			p.Purchases = append(p.Purchases, FiveHillGiftPurchase{PlayerID: r.ID, Union: m.Union, MallID: id})
		}
		p.Synced[receipt] = n
	}
	return writePrivate(w, fiveHillGiftKey, p)
}

func (e *Engine) FiveHillGiftCommand(w, r *storage.Role, op string, id int64) (any, error) {
	if id != FiveHillActivityID {
		return nil, Deny("unknown five hill activity")
	}
	p, err := e.fiveHillGifts(w, r)
	if err != nil {
		return nil, err
	}
	m := p.Members[r.ID]
	c, err := readPrivate[fiveHillGiftClaims](r, fiveHillGiftKey)
	if err != nil {
		return nil, err
	}
	if c.Begin != p.Begin {
		c = fiveHillGiftClaims{Begin: p.Begin}
	}
	if c.Used == nil {
		c.Used = map[int64]bool{}
	}
	switch op {
	case "getMallBuyMemberInfo":
		counts := map[int64]int64{}
		for _, v := range p.Purchases {
			if v.Union == m.Union {
				counts[v.PlayerID]++
			}
		}
		ids := make([]int64, 0, len(counts))
		for id := range counts {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := make([]any, 0, len(ids))
		for _, id := range ids {
			list = append(list, map[string]any{"playerId": id, "cnt": counts[id]})
		}
		return map[string]any{"buyInfoList": list}, nil
	case "getUnionEnergy":
		for i, v := range p.Purchases {
			index := int64(i + 1)
			if v.Union != m.Union || c.Used[index] {
				continue
			}
			award := NewAward()
			if err = e.Grant(r, award, p.EnergyItem, p.EnergyCount); err != nil {
				return nil, err
			}
			c.Used[index] = true
			if err = writePrivate(r, fiveHillGiftKey, c); err != nil {
				return nil, err
			}
			return map[string]any{"showPlayerId": v.PlayerID, "mallId": v.MallID}, nil
		}
		return nil, Deny("five hill union gifts exhausted")
	default:
		return nil, Deny("unsupported five hill gift operation")
	}
}
