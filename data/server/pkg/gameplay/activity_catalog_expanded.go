package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// This is a server-owned live-ops catalog. Item identities and shop categories
// are from the shipped client; quantities and prices are local game rules.
//
//go:embed catalogs/activity_offers.json
var expandedCatalogJSON []byte

type expandedCatalogOffer struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	ShopType int64           `json:"shopType"`
	Param    string          `json:"param"`
	CostItem int64           `json:"costItem"`
	Cost     int64           `json:"cost"`
	Limit    int64           `json:"limit"`
	Daily    bool            `json:"daily"`
	Rewards  []ActivityPrize `json:"rewards"`
}
type expandedCatalogActivity struct {
	ActivityID int64                  `json:"activityId"`
	Offers     []expandedCatalogOffer `json:"offers"`
}

var expandedCatalog, expandedCatalogError = loadExpandedCatalog()

func loadExpandedCatalog() ([]expandedCatalogActivity, error) {
	var catalog []expandedCatalogActivity
	if err := json.Unmarshal(expandedCatalogJSON, &catalog); err != nil {
		return nil, fmt.Errorf("activity catalog: %w", err)
	}
	seen := map[int64]bool{}
	for _, activity := range catalog {
		if activity.ActivityID <= 0 || seen[activity.ActivityID] || len(activity.Offers) == 0 {
			return nil, fmt.Errorf("invalid activity catalog section: %d", activity.ActivityID)
		}
		seen[activity.ActivityID] = true
		ids := map[int64]bool{}
		for _, row := range activity.Offers {
			if row.ID < 101 || row.ID > 999 || ids[row.ID] || row.Name == "" || row.ShopType <= 0 || row.Limit < 1 || row.Limit > 100 || row.Cost < 1 || row.Cost > 1000000000 || row.CostItem <= 0 || len(row.Rewards) == 0 || len(row.Rewards) > 8 {
				return nil, fmt.Errorf("invalid activity catalog offer: %d/%d", activity.ActivityID, row.ID)
			}
			ids[row.ID] = true
			for _, reward := range row.Rewards {
				if reward.Item <= 0 || reward.Count <= 0 || reward.Count > 1000000000 {
					return nil, fmt.Errorf("invalid activity catalog reward: %d/%d", activity.ActivityID, row.ID)
				}
			}
		}
	}
	return catalog, nil
}

func (e *Engine) withExpandedActivityCatalog(d ActivityDefinition) (ActivityDefinition, error) {
	if expandedCatalogError != nil {
		return d, expandedCatalogError
	}
	for _, activity := range expandedCatalog {
		if activity.ActivityID != d.ID {
			continue
		}
		if !d.Publish {
			return d, fmt.Errorf("expanded catalog targets unpublished activity %d", d.ID)
		}
		for _, row := range activity.Offers {
			for _, old := range d.Mall {
				if old.ID == row.ID {
					return d, fmt.Errorf("duplicate activity offer %d/%d", d.ID, row.ID)
				}
			}
			if e.Config.Get("Item", row.CostItem) == nil {
				return d, fmt.Errorf("unknown activity cost item %d", row.CostItem)
			}
			slots := ActivitySlots{}
			for _, reward := range row.Rewards {
				if e.Config.Get("Item", reward.Item) == nil {
					return d, fmt.Errorf("unknown activity reward item %d", reward.Item)
				}
				slots = append(slots, []ActivityPrize{reward})
			}
			d.Mall = append(d.Mall, ActivityOffer{ID: row.ID, CostItem: row.CostItem, Cost: row.Cost, Limit: row.Limit, Daily: row.Daily, Rewards: slots})
		}
	}
	return d, nil
}

// Run after specialized decorators: they classify legacy IDs only. New offers
// have explicit native categories, without inheriting fund/advertisement flags.
func decorateExpandedActivityCatalog(d ActivityDefinition, detail map[string]any) {
	for _, activity := range expandedCatalog {
		if activity.ActivityID != d.ID {
			continue
		}
		common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
		for _, raw := range common["mallConfig"].([]any) {
			mall := raw.(map[string]any)
			row := mall["mallTempMsg"].(map[string]any)
			for _, offer := range activity.Offers {
				if row["id"] == offer.ID {
					row["name"], row["shopType"], row["param"] = offer.Name, offer.ShopType, offer.Param
					mall["fundParam"] = ""
					break
				}
			}
		}
	}
}
