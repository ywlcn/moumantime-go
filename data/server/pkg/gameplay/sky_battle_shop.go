package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

// Local missing-liveops rules: score currency, two fixed rewards and weekly caps.
func skyBattleShopOffers() []ActivityOffer {
	return themedBaseShopOffers(805, specialShopOffers(805))
}
func (e *Engine) skyBattleShopDetail(r *storage.Role) ([]any, []any, error) {
	p, err := e.activityProgress(r, 805)
	if err != nil {
		return nil, nil, err
	}
	mall, counts := []any{}, []any{}
	for _, o := range skyBattleShopOffers() {
		n := p.Buys[e.offerKey(o)]
		if n < 0 || n > o.Limit {
			return nil, nil, fmt.Errorf("invalid persisted sky shop count")
		}
		mall = append(mall, map[string]any{"activityId": 805, "fundParam": "", "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": specialShopName(805, o.ID), "shopType": 344, "reward": prizeString(o.Rewards), "category": 0, "price": fmt.Sprintf("%d=%d", o.CostItem, o.Cost), "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": 2, "buyLimit": o.Limit, "sort": o.ID, "param": "0|0|0|0", "onePurchaseLimit": o.Limit}})
		counts = append(counts, map[string]any{"mallId": o.ID, "count": n})
	}
	return mall, counts, nil
}
func (e *Engine) SkyBattleShopBuy(r *storage.Role, args map[string]any) (any, error) {
	if !e.SkyBattlePublished(r) {
		return nil, Deny("sky shop locked or closed")
	}
	if len(args) != 3 {
		return nil, Deny("invalid sky shop fields")
	}
	id, ok := activityNumber(args["activityId"])
	if !ok || id != 805 {
		return nil, Deny("invalid sky shop activity")
	}
	mid, ok := activityNumber(args["mallId"])
	n, ok2 := activityNumber(args["count"])
	if !ok || !ok2 || n <= 0 || n > 100 {
		return nil, Deny("invalid sky shop purchase")
	}
	var offer *ActivityOffer
	for _, o := range skyBattleShopOffers() {
		if o.ID == mid {
			x := o
			offer = &x
		}
	}
	if offer == nil {
		return nil, Deny("unknown sky shop offer")
	}
	o := *offer
	p, err := e.activityProgress(r, 805)
	if err != nil {
		return nil, err
	}
	key := e.offerKey(o)
	old := p.Buys[key]
	if old < 0 || old > o.Limit {
		return nil, fmt.Errorf("invalid persisted sky shop count")
	}
	if n > o.Limit-old {
		return nil, Deny("sky shop purchase limit")
	}
	if err = Spend(r, o.CostItem, o.Cost*n); err != nil {
		return nil, err
	}
	a := NewAward()
	if err = e.grantActivitySlots(r, a, o.Rewards, nil, n); err != nil {
		return nil, err
	}
	p.Buys[key] += n
	if err = saveActivityProgress(r, 805, p); err != nil {
		return nil, err
	}
	return a, nil
}
