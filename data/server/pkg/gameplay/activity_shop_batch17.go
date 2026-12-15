package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed catalogs/activity_shop_batch17.json
var batch17ShopJSON []byte
var batch17Shops = func() struct {
	Version    int
	Shops      []expandedCatalogActivity
	LaurelFund []ActivityObjective
} {
	var c struct {
		Version    int
		Shops      []expandedCatalogActivity
		LaurelFund []ActivityObjective
	}
	if err := json.Unmarshal(batch17ShopJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Shops) != 2 || len(c.LaurelFund) != 12 {
		panic("invalid batch17 shops")
	}
	return c
}()

func withBatch17Shops(d ActivityDefinition) (ActivityDefinition, error) {
	for _, section := range batch17Shops.Shops {
		if section.ActivityID == d.ID {
			for _, row := range section.Offers {
				for _, old := range d.Mall {
					if old.ID == row.ID {
						return d, fmt.Errorf("duplicate batch17 mall")
					}
				}
				d.Mall = append(d.Mall, completionShopOffer(row))
			}
		}
	}
	if d.ID == 868 {
		d.Funds = true
		d.Conditions = append(d.Conditions, batch17Shops.LaurelFund...)
		for tier := int64(1); tier <= 2; tier++ {
			d.Mall = append(d.Mall, ActivityOffer{ID: 41000 + tier, CostItem: 101000, Cost: tier * 300, Limit: 1, Tier: tier})
		}
	}
	d.Mall = themedBaseShopOffers(d.ID, d.Mall)
	return d, nil
}
func decorateBatch17Shops(d ActivityDefinition, detail map[string]any) {
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, raw := range common["mallConfig"].([]any) {
		m := raw.(map[string]any)
		o := m["mallTempMsg"].(map[string]any)
		id, _ := activityNumber(o["id"])
		for _, section := range batch17Shops.Shops {
			if section.ActivityID == d.ID {
				for _, row := range section.Offers {
					if row.ID == id {
						o["name"], o["shopType"], o["param"] = row.Name, row.ShopType, row.Param
						m["fundParam"] = ""
					}
				}
			}
		}
		if d.ID == 868 && (id == 41001 || id == 41002) {
			tier := id - 41000
			o["name"], o["shopType"], o["param"] = "月桂秘令", int64(305), "0|0|0|0"
			m["fundParam"] = fmt.Sprintf("%d|7|0|1", tier)
		}
	}
	if d.ID == 868 {
		for _, raw := range common["conditionConfig"].([]any) {
			c := raw.(map[string]any)
			id, _ := activityNumber(c["conditionId"])
			if id >= 38501 && id <= 38512 {
				c["title"], c["desc"], c["extendParam"] = "月桂秘令", "本期累计祈愿{0}次", "0"
			}
		}
	}
}
