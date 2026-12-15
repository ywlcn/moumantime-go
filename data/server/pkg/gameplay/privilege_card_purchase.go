package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

//go:embed catalogs/privilege_cards.json
var privilegeCardCatalogJSON []byte

type privilegeProduct struct {
	MallID           int64   `json:"mallId"`
	Kind             int64   `json:"kind"`
	ShopType         int64   `json:"shopType"`
	CardItem         int64   `json:"cardItem"`
	Unlock           []int64 `json:"unlock"`
	DurationDays     int64   `json:"durationDays"`
	MaxDaysConstant  string  `json:"maxDaysConstant"`
	ExpiryAttributes []int64 `json:"expiryAttributes"`
	CalendarDays     bool    `json:"calendarDays"`
	Permanent        bool    `json:"permanent"`
	PermanentValue   *int64  `json:"permanentValue,omitempty"`
	GrantUnlock      []int64 `json:"grantUnlock,omitempty"`
}

var privilegeProducts, privilegeProductsErr = loadPrivilegeProducts()

func loadPrivilegeProducts() (map[int64]privilegeProduct, error) {
	var rows []privilegeProduct
	if err := json.Unmarshal(privilegeCardCatalogJSON, &rows); err != nil {
		return nil, err
	}
	result := map[int64]privilegeProduct{}
	for _, row := range rows {
		if _, exists := result[row.MallID]; exists || row.MallID <= 0 || row.Kind <= 0 || len(row.ExpiryAttributes) == 0 || (!row.Permanent && (row.DurationDays <= 0 || row.MaxDaysConstant == "")) {
			return nil, fmt.Errorf("invalid privilege product %d", row.MallID)
		}
		result[row.MallID] = row
	}
	return result, nil
}

// Card items are entitlements, not bag inventory: the original UI hides
// Item.type=33 from its purchase award list.
func privilegeCardProduct(mallID int64) int64 {
	return privilegeProducts[mallID].Kind
}

// Keep server-side consumers and the client's ActivityDt derived entitlement
// flags aligned after purchase and on the normal login/mutation sync path.
func (e *Engine) syncPurchasedPrivilegeCards(r *storage.Role) {
	if end := Get(r, 1025); end > 0 {
		r.Set(28063, end >= e.Sec())
	}
	if Get(r, 4025) > 0 {
		r.Set(29063, true)
	}
}

// Called only inside TongBaoRecharge's cloned role/receipt transaction.
// Prices and immediate rewards come from native tables; 30/7-day validity and
// renewal maxima match the original privilegeCard page's renewal checks.
func (e *Engine) purchasePrivilegeCard(r *storage.Role, mallID int64) (*Award, error) {
	kind := privilegeCardProduct(mallID)
	product := privilegeProducts[mallID]
	if privilegeProductsErr != nil {
		return nil, privilegeProductsErr
	}
	if kind == 0 {
		return nil, Deny("unsupported privilege card")
	}
	for _, unlock := range product.Unlock {
		if Get(r, Key(2004, unlock)) == 0 {
			return nil, Deny("privilege card locked")
		}
	}
	row := e.Config.Get("MallConfig", mallID)
	if row == nil || row.N("shopType") != product.ShopType || row.N("buyLimitType") != 0 || row.N("isDouble") != 0 {
		return nil, Deny("invalid privilege card product")
	}
	price := e.Config.Get("RechargePrice", row.N("rechargeId"))
	if price == nil || price.N("tong_bao") <= 0 || row.N("price") != row.N("rechargeId") {
		return nil, Deny("invalid privilege card price")
	}
	now := e.Sec()
	ends := map[int64]int64{}
	for _, key := range product.ExpiryAttributes {
		if product.Permanent {
			if Get(r, key) != 0 || kind == 2 && Get(r, 29063) != 0 {
				return nil, Deny("permanent card already active")
			}
			value := int64(1)
			if product.PermanentValue != nil {
				value = *product.PermanentValue
			}
			ends[key] = value
			continue
		}
		maximum := e.Config.Constants.N(product.MaxDaysConstant)
		if maximum < product.DurationDays || maximum > 3650 {
			return nil, Deny("invalid privilege renewal configuration")
		}
		if product.CalendarDays {
			day := (now + 28800) / 86400
			endDay := max(day, (Get(r, key)+28800)/86400) + product.DurationDays
			if endDay-day > maximum {
				return nil, Deny("week card renewal limit")
			}
			ends[key] = endDay*86400 - 28800
		} else {
			end := max(now, Get(r, key)) + product.DurationDays*86400
			if end-now > maximum*86400 {
				return nil, Deny("month card renewal limit")
			}
			ends[key] = end
		}
	}
	if err := Spend(r, 101035, price.N("tong_bao")); err != nil {
		return nil, err
	}
	award := NewAward()
	raw, _ := row["reward"].(string)
	cardItem := product.CardItem
	cardCount := 0
	for _, reward := range strings.Split(raw, "|") {
		pair := strings.Split(reward, "=")
		if len(pair) != 2 {
			return nil, Deny("invalid privilege reward")
		}
		id, er1 := strconv.ParseInt(pair[0], 10, 64)
		count, er2 := strconv.ParseInt(pair[1], 10, 64)
		if er1 != nil || er2 != nil || count <= 0 {
			return nil, Deny("invalid privilege reward")
		}
		if id == cardItem && count == 1 && e.Config.Get("Item", id).N("type") == 33 {
			cardCount++
			continue
		}
		if err := e.Grant(r, award, id, count); err != nil {
			return nil, err
		}
	}
	if cardCount != 1 {
		return nil, Deny("missing privilege entitlement")
	}
	for key, end := range ends {
		if product.Permanent && kind >= 13 {
			r.Set(key, true)
		} else {
			r.Set(key, end)
		}
	}
	for _, mod := range product.GrantUnlock {
		if Get(r, Key(2004, mod)) == 0 {
			r.Set(Key(2004, mod), 1)
		}
	}
	e.syncPurchasedPrivilegeCards(r)
	if err := e.creditRecharge(r, row.N("rechargeId")); err != nil {
		return nil, err
	}
	return award, nil
}
