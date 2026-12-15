package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

// Display and settlement read the same configured items and weekly caps.
func joyCivilShopOffers() []ActivityOffer {
	return themedBaseShopOffers(816, specialShopOffers(816))
}
func (e *Engine) joyCivilShopDetail(r *storage.Role) ([]any, []any, error) {
	p, err := e.activityProgress(r, 816)
	if err != nil {
		return nil, nil, err
	}
	mall, counts := []any{}, []any{}
	for _, o := range joyCivilShopOffers() {
		n := p.Buys[e.offerKey(o)]
		if n < 0 || n > o.Limit {
			return nil, nil, fmt.Errorf("invalid persisted civilization shop count")
		}
		mall = append(mall, map[string]any{"activityId": 816, "fundParam": "", "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": specialShopName(816, o.ID), "shopType": 325, "reward": prizeString(o.Rewards), "category": 0, "price": fmt.Sprintf("%d=%d", o.CostItem, o.Cost), "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": 2, "buyLimit": o.Limit, "sort": o.ID, "param": "0|0|0|0", "onePurchaseLimit": o.Limit}})
		counts = append(counts, map[string]any{"mallId": o.ID, "count": n})
	}
	return e.appendCompletionShopRows(r, 816, mall, counts)
}
func (e *Engine) JoyLifeCivilShopBuy(r *storage.Role, args map[string]any) (any, error) {
	if !e.JoyLifePublished(r) {
		return nil, Deny("civilization shop locked or closed")
	}
	if len(args) != 3 {
		return nil, Deny("invalid civilization shop fields")
	}
	id, ok := activityNumber(args["activityId"])
	if !ok || id != 816 {
		return nil, Deny("invalid civilization shop activity")
	}
	mid, ok := activityNumber(args["mallId"])
	n, ok2 := activityNumber(args["count"])
	if !ok || !ok2 || n <= 0 || n > 100 {
		return nil, Deny("invalid civilization shop purchase")
	}
	var offer *ActivityOffer
	for _, o := range joyCivilShopOffers() {
		if o.ID == mid {
			x := o
			offer = &x
		}
	}
	if offer == nil {
		return nil, Deny("unknown civilization shop offer")
	}
	o := *offer
	p, err := e.activityProgress(r, 816)
	if err != nil {
		return nil, err
	}
	key := e.offerKey(o)
	old := p.Buys[key]
	if old < 0 || old > o.Limit {
		return nil, fmt.Errorf("invalid persisted civilization shop count")
	}
	if n > o.Limit-old {
		return nil, Deny("civilization shop purchase limit")
	}
	if err = Spend(r, o.CostItem, o.Cost*n); err != nil {
		return nil, err
	}
	a := NewAward()
	if err = e.grantActivitySlots(r, a, o.Rewards, nil, n); err != nil {
		return nil, err
	}
	p.Buys[key] += n
	if err = saveActivityProgress(r, 816, p); err != nil {
		return nil, err
	}
	return a, nil
}
