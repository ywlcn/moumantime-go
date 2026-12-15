package gameplay

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

//go:embed catalogs/six_camp_catalog.json
var sixCampCatalogJSON []byte

type sixCampMeritTier struct {
	Threshold int64
	Rewards   []ActivityPrize
}
type sixCampCatalogRankTier struct {
	Min, Max int64
	Rewards  []ActivityPrize
}
type sixCampCatalogOffer struct {
	ID, CostItem, Cost, Limit int64
	Name                      string
	Daily, Gift               bool
	Rewards                   []ActivityPrize
}
type sixCampCatalogProfile struct{ ShopType, GiftType int64 }
type sixCampCatalogData struct {
	Version             int64
	Morale, Positions   []map[string]any
	MeritTiers          []sixCampMeritTier
	RankTiers           []sixCampCatalogRankTier
	VariantEntryRewards []ActivityPrize
	Offers              []sixCampCatalogOffer
	Profiles            map[int64]sixCampCatalogProfile
}

var sixCampCatalog = func() sixCampCatalogData {
	var c sixCampCatalogData
	if err := json.Unmarshal(sixCampCatalogJSON, &c); err != nil {
		panic(err)
	}
	if len(c.MeritTiers) != 9 || len(c.Morale) == 0 || len(c.Positions) != 2 {
		panic("invalid six camp catalog dimensions")
	}
	var previous int64
	for _, t := range c.MeritTiers {
		if t.Threshold <= previous || len(t.Rewards) == 0 {
			panic("invalid six camp merit tier")
		}
		previous = t.Threshold
		for _, r := range t.Rewards {
			if r.Item <= 0 || r.Count <= 0 {
				panic("invalid six camp reward")
			}
		}
	}
	seen := map[int64]bool{}
	for _, o := range c.Offers {
		if o.ID < 1 || seen[o.ID] || o.Cost <= 0 || o.Cost > 100000 || o.Limit < 1 || o.Limit > 100 || len(o.Rewards) == 0 {
			panic("invalid six camp offer")
		}
		seen[o.ID] = true
	}
	return c
}()

func sixCampCatalogVersion() string { return fmt.Sprintf("%x", sha256.Sum256(sixCampCatalogJSON))[:12] }
func sixCampCatalogRows(rows []map[string]any) []any {
	out := make([]any, 0, len(rows))
	for _, r := range rows {
		m := map[string]any{}
		for k, v := range r {
			m[k] = v
		}
		out = append(out, m)
	}
	return out
}
func sixCampCatalogSlots(prizes []ActivityPrize) ActivitySlots {
	out := make(ActivitySlots, 0, len(prizes))
	for _, p := range prizes {
		out = append(out, []ActivityPrize{p})
	}
	return out
}
func sixCampCatalogRewards(prizes []ActivityPrize) string {
	return conditionPrizeString(sixCampCatalogSlots(prizes))
}
func sixCampCatalogUnlock(id int64) int64 {
	if p, ok := SixCampVariant(id); ok {
		return p.Module
	}
	if id == 812 || id == 815 {
		return 1034
	}
	return 0
}
func sixCampCatalogOffers() []ActivityOffer {
	out := []ActivityOffer{}
	for _, o := range sixCampCatalog.Offers {
		out = append(out, ActivityOffer{ID: o.ID, CostItem: o.CostItem, Cost: o.Cost, Limit: o.Limit, Daily: o.Daily, Rewards: sixCampCatalogSlots(o.Rewards)})
	}
	return out
}

func (e *Engine) sixCampCatalogShopDetail(r *storage.Role, id int64) ([]any, []any, error) {
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, nil, err
	}
	profile, ok := sixCampCatalog.Profiles[id]
	if !ok {
		return nil, nil, Deny("unknown six camp shop")
	}
	malls, counts := []any{}, []any{}
	offers := sixCampCatalogOffers()
	for i, o := range offers {
		c := sixCampCatalog.Offers[i]
		kind, param, refresh := profile.ShopType, "4|0|0|0", int64(2)
		if c.Gift {
			kind, param = profile.GiftType, "0|0|0|0"
		}
		if c.Daily {
			refresh = 1
		}
		n := p.Buys[e.offerKey(o)]
		if n < 0 || n > o.Limit {
			return nil, nil, fmt.Errorf("invalid six camp shop receipt")
		}
		malls = append(malls, map[string]any{"activityId": id, "fundParam": "", "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": c.Name, "shopType": kind, "reward": prizeString(o.Rewards), "category": 0, "price": fmt.Sprintf("%d=%d", o.CostItem, o.Cost), "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": refresh, "buyLimit": o.Limit, "sort": o.ID, "param": param, "onePurchaseLimit": o.Limit}})
		counts = append(counts, map[string]any{"mallId": o.ID, "count": n})
	}
	return malls, counts, nil
}

// Called inside the existing role transaction and request receipt boundary.
func (e *Engine) SixCampCatalogShopBuy(r *storage.Role, args map[string]any) (any, error) {
	id, ok := activityNumber(args["activityId"])
	mid, ok2 := activityNumber(args["mallId"])
	n, ok3 := activityNumber(args["count"])
	unlock := sixCampCatalogUnlock(id)
	start, _, _ := e.activityPeriod()
	if len(args) != 3 || !ok || !ok2 || !ok3 || unlock == 0 || Get(r, Key(2004, unlock)) == 0 || n < 1 || n > 100 || e.Sec() < start || e.Sec() >= start+144*3600 {
		return nil, Deny("six camp shop unavailable")
	}
	o, err := offer(ActivityDefinition{Mall: sixCampCatalogOffers()}, mid)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	key := e.offerKey(o)
	old := p.Buys[key]
	if old < 0 || old > o.Limit || n > o.Limit-old {
		return nil, Deny("six camp shop purchase limit")
	}
	if err = Spend(r, o.CostItem, o.Cost*n); err != nil {
		return nil, err
	}
	award := NewAward()
	if err = e.grantActivitySlots(r, award, o.Rewards, nil, n); err != nil {
		return nil, err
	}
	p.Buys[key] += n
	if err = saveActivityProgress(r, id, p); err != nil {
		return nil, err
	}
	return award, nil
}
