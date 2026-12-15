package gameplay

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

//go:embed catalogs/activity_shop_completion.json
var activityShopCompletionJSON []byte
var activityShopCompletion = func() []expandedCatalogActivity {
	var rows []expandedCatalogActivity
	d := json.NewDecoder(bytes.NewReader(activityShopCompletionJSON))
	d.DisallowUnknownFields()
	if err := d.Decode(&rows); err != nil {
		panic(err)
	}
	activities := map[int64]bool{}
	for _, section := range rows {
		if activities[section.ActivityID] || len(section.Offers) == 0 {
			panic("duplicate or empty completion shop")
		}
		activities[section.ActivityID] = true
		seen := map[int64]bool{}
		for _, o := range section.Offers {
			if o.ID < 40001 || o.ID > 40999 || seen[o.ID] || o.Cost <= 0 || o.Cost > 1000000000 || o.Limit <= 0 || o.Limit > 100 || o.ShopType <= 0 || o.Name == "" || len(o.Rewards) == 0 {
				panic("invalid completion offer")
			}
			seen[o.ID] = true
			for _, r := range o.Rewards {
				if r.Item <= 0 || r.Count <= 0 || r.Count > 1000000000 {
					panic("invalid completion reward")
				}
			}
		}
	}
	return rows
}()

func completionShopRows(id int64) []expandedCatalogOffer {
	for _, section := range activityShopCompletion {
		if section.ActivityID == id {
			return section.Offers
		}
	}
	return nil
}
func completionShopHasOffer(id, mid int64) bool {
	for _, o := range completionShopRows(id) {
		if o.ID == mid {
			return true
		}
	}
	return false
}
func completionShopOffer(row expandedCatalogOffer) ActivityOffer {
	o := ActivityOffer{ID: row.ID, CostItem: row.CostItem, Cost: row.Cost, Limit: row.Limit, Daily: row.Daily}
	for _, reward := range row.Rewards {
		o.Rewards = append(o.Rewards, []ActivityPrize{reward})
	}
	return o
}
func withActivityShopCompletion(d ActivityDefinition) (ActivityDefinition, error) {
	for _, row := range completionShopRows(d.ID) {
		for _, old := range d.Mall {
			if old.ID == row.ID {
				return d, fmt.Errorf("duplicate completion offer %d/%d", d.ID, row.ID)
			}
		}
		d.Mall = append(d.Mall, completionShopOffer(row))
	}
	return d, nil
}
func decorateActivityShopCompletion(d ActivityDefinition, detail map[string]any) {
	rows := completionShopRows(d.ID)
	if len(rows) == 0 {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, raw := range common["mallConfig"].([]any) {
		mall := raw.(map[string]any)
		m := mall["mallTempMsg"].(map[string]any)
		for _, o := range rows {
			if m["id"] == o.ID {
				m["name"], m["shopType"], m["param"] = o.Name, o.ShopType, o.Param
				mall["fundParam"] = ""
				break
			}
		}
	}
}
func (e *Engine) appendCompletionShopRows(r *storage.Role, id int64, malls, counts []any) ([]any, []any, error) {
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, nil, err
	}
	for _, row := range completionShopRows(id) {
		o := completionShopOffer(row)
		n := p.Buys[e.offerKey(o)]
		if n < 0 || n > o.Limit {
			return nil, nil, fmt.Errorf("invalid completion purchase count")
		}
		limitType := 0
		if o.Daily {
			limitType = 1
		}
		malls = append(malls, map[string]any{"activityId": id, "fundParam": "", "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": row.Name, "shopType": row.ShopType, "reward": prizeString(o.Rewards), "category": 0, "price": fmt.Sprintf("%d=%d", o.CostItem, o.Cost), "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": limitType, "buyLimit": o.Limit, "sort": o.ID, "param": row.Param, "onePurchaseLimit": o.Limit}})
		counts = append(counts, map[string]any{"mallId": o.ID, "count": n})
	}
	return malls, counts, nil
}
func (e *Engine) AppendCompletionShopDetail(r *storage.Role, id int64, detail map[string]any) error {
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	malls, counts, err := e.appendCompletionShopRows(r, id, common["mallConfig"].([]any), detail["mallBuyCountList"].([]any))
	if err != nil {
		return err
	}
	common["mallConfig"], detail["mallBuyCountList"] = malls, counts
	if id == 814 {
		params := common["paramConfig"].([]any)
		found := false
		for _, raw := range params {
			row := raw.(map[string]any)
			if row["param"] == "EXCHANGE_SCORE_ITEM_ID" {
				row["value"] = "101000"
				found = true
			}
		}
		if !found {
			params = append(params, map[string]any{"param": "EXCHANGE_SCORE_ITEM_ID", "value": "101000"})
		}
		common["paramConfig"] = params
	}
	return stampActivityConfig(detail)
}

// Special JoyLife activities do not use generic definitions. This command is
// called inside the same transactional receipt boundary as existing shops.
func (e *Engine) CompletionShopBuy(r *storage.Role, id int64, args map[string]any) (any, error) {
	unlocked := false
	switch id {
	case 813:
		start, _, _ := e.activityPeriod()
		unlocked = Get(r, Key(2004, 5038)) > 0 && e.Sec() >= start+34*3600 && e.Sec() < start+106*3600
	case 814, 816, 817:
		unlocked = e.JoyLifePublished(r)
	case 809:
		unlocked = Get(r, Key(2004, 975)) > 0
	case 818:
		unlocked = Get(r, Key(2004, 8022)) > 0
	}
	if !unlocked || !e.activityOpen() {
		return nil, Deny("completion shop unavailable")
	}
	return e.buyCompletionShopOffer(r, id, args)
}

func (e *Engine) buyCompletionShopOffer(r *storage.Role, id int64, args map[string]any) (any, error) {
	aid, ok := activityNumber(args["activityId"])
	mid, mok := activityNumber(args["mallId"])
	n, nok := activityNumber(args["count"])
	if len(args) != 3 || !ok || aid != id || !mok || !nok || n <= 0 || n > 100 {
		return nil, Deny("invalid completion purchase")
	}
	var found *expandedCatalogOffer
	for _, row := range completionShopRows(id) {
		if row.ID == mid {
			x := row
			found = &x
			break
		}
	}
	if found == nil {
		return nil, Deny("unknown completion offer")
	}
	o := completionShopOffer(*found)
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	key := e.offerKey(o)
	old := p.Buys[key]
	if old < 0 || old > o.Limit {
		return nil, fmt.Errorf("invalid completion purchase count")
	}
	if n > o.Limit-old {
		return nil, Deny("completion purchase limit")
	}
	if err = Spend(r, o.CostItem, o.Cost*n); err != nil {
		return nil, err
	}
	award := NewAward()
	if id == 813 {
		for _, slot := range o.Rewards {
			for _, reward := range slot {
				if err = e.grantYanFireInventory(r, award, reward.Item, reward.Count*n); err != nil {
					return nil, err
				}
			}
		}
	} else if err = e.grantActivitySlots(r, award, o.Rewards, nil, n); err != nil {
		return nil, err
	}
	p.Buys[key] += n
	if err = saveActivityProgress(r, id, p); err != nil {
		return nil, err
	}
	return award, nil
}
