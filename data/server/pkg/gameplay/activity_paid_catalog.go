package gameplay

import (
	"strconv"
	"strings"
)

// Instance 802 explicitly uses original LocalActivityMall round 2. These rows
// supplement the local free/jade offers; no existing offer changes currency.
func (e *Engine) withPaidActivityOffers(d ActivityDefinition) (ActivityDefinition, error) {
	if d.ID != 802 {
		return d, nil
	}
	seen := map[int64]bool{}
	for _, old := range d.Mall {
		seen[old.ID] = true
	}
	for _, row := range e.Config.Tables["LocalActivityMall"] {
		if row.N("activity") != d.Type || row.N("childType") != d.Child || row.N("round") != d.Round {
			continue
		}
		id := row.N("id")
		rawID, _ := row["rechargeId"].(string)
		rid, err := strconv.ParseInt(rawID, 10, 64)
		price, _ := row["price"].(string)
		cfg := e.Config.Get("RechargePrice", rid)
		if err != nil || rid <= 0 || cfg == nil || cfg.N("tong_bao") <= 0 || cfg.N("vip_exp") < 0 || price != rawID || seen[id] || id <= 0 || row.N("category") != 1 || row.N("buyLimit") <= 0 || row.N("buyLimitType") != 0 || row.N("vip_limit") != 0 || row.N("priceAdd") != 0 || row.N("isDouble") != 0 {
			return d, Deny("unsupported native activity paid configuration")
		}
		raw, _ := row["rewards"].(string)
		slots := ActivitySlots{}
		for _, group := range strings.Split(raw, ";") {
			slot := []ActivityPrize{}
			for _, reward := range strings.Split(group, "|") {
				pair := strings.Split(reward, "=")
				if len(pair) != 2 {
					return d, Deny("invalid activity paid reward")
				}
				item, er1 := strconv.ParseInt(pair[0], 10, 64)
				n, er2 := strconv.ParseInt(pair[1], 10, 64)
				if er1 != nil || er2 != nil || item <= 0 || n <= 0 || n > 9007199254740991 || e.Config.Get("Item", item) == nil {
					return d, Deny("invalid activity paid item")
				}
				slot = append(slot, ActivityPrize{item, n})
			}
			slots = append(slots, slot)
		}
		seen[id] = true
		d.Mall = append(d.Mall, ActivityOffer{ID: id, RechargeID: rid, NativeMall: row, CostItem: 101035, Cost: cfg.N("tong_bao"), Limit: row.N("buyLimit"), Rewards: slots})
	}
	return d, nil
}
