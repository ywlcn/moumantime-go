package gameplay

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalogs/activity_shop_base_themes.json
var baseShopThemesJSON []byte

type baseShopTheme struct {
	ActivityID, MallID int64
	Before             string
	Rewards            ActivitySlots
}

var baseShopThemes = func() []baseShopTheme {
	var rows []baseShopTheme
	if err := json.Unmarshal(baseShopThemesJSON, &rows); err != nil {
		panic(err)
	}
	return rows
}()

func themedBaseShopOffers(id int64, offers []ActivityOffer) []ActivityOffer {
	out := append([]ActivityOffer(nil), offers...)
	for i := range out {
		// Native recharge catalog rows keep their original contractual reward.
		if out[i].RechargeID > 0 || out[i].NativeMall != nil {
			continue
		}
		for _, row := range baseShopThemes {
			if row.ActivityID == id && row.MallID == out[i].ID {
				out[i].Rewards = cloneActivitySlots(row.Rewards)
			}
		}
	}
	return out
}
