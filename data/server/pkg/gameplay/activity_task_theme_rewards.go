package gameplay

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalogs/activity_task_theme_rewards.json
var activityTaskThemeJSON []byte
var activityTaskThemes = func() struct {
	Version           int
	Activities        map[int64][]int64
	SignatureItems    map[int64]int64
	CivilizationFunds []int64
} {
	var c struct {
		Version           int
		Activities        map[int64][]int64
		SignatureItems    map[int64]int64
		CivilizationFunds []int64
	}
	if err := json.Unmarshal(activityTaskThemeJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 {
		panic("invalid task reward catalog")
	}
	return c
}()

func activityTaskThemePrizes(id, cid, tier int64) []ActivityPrize {
	items := activityTaskThemes.Activities[id]
	if id >= 10000 && id < 100000 {
		items = activityTaskThemes.Activities[266]
	}
	if id >= 600 && id <= 652 {
		items = activityTaskThemes.CivilizationFunds
	}
	if len(items) == 0 {
		return nil
	}
	at := int((cid + id) % int64(len(items)))
	baseCount := int64(1) + min(cid%100, 30)/3 + tier
	item := items[at]
	if id >= 600 && id <= 652 {
		baseCount *= 1 + (id-600)/3
	}
	count := baseCount
	if item == 100000 || item == 100001 {
		count *= 1000
	}
	out := []ActivityPrize{{Item: item, Count: count}}
	second := items[(at+1)%len(items)]
	secondCount := baseCount + 1
	if second == 100000 || second == 100001 {
		secondCount *= 1000
	}
	if second != item {
		out = append(out, ActivityPrize{Item: second, Count: secondCount})
	}
	signatureID := id
	if id >= 10000 && id < 100000 {
		signatureID = 266
	}
	if signature := activityTaskThemes.SignatureItems[signatureID]; signature > 0 && signature != item && signature != second {
		n := baseCount
		if signature == 100000 || signature == 100001 {
			n *= 1000
		}
		out = append(out, ActivityPrize{Item: signature, Count: n})
	}
	coins := (id%1000)*37 + (cid%100)*100 + tier*17 + 1
	for i := range out {
		if out[i].Item == 100000 {
			out[i].Count += coins
			return out
		}
	}
	return append(out, ActivityPrize{Item: 100000, Count: coins})
}

func activityTaskThemeSlots(id, cid int64, base ActivitySlots) ActivitySlots {
	out := cloneActivitySlots(base)
	for _, p := range activityTaskThemePrizes(id, cid, 0) {
		out = append(out, []ActivityPrize{p})
	}
	return out
}

func sixCampTaskThemeRewards(id int64, tier int) []ActivityPrize {
	out := append([]ActivityPrize(nil), sixCampCatalog.MeritTiers[tier].Rewards...)
	return append(out, activityTaskThemePrizes(id, int64(tier+1), 0)...)
}

// Keep every original reward and claim identity. Newly appended guaranteed
// slots vary by the activity's own usable items and milestone; no receipt reset.
func applyActivityTaskThemeRewards(d ActivityDefinition) ActivityDefinition {
	d.Conditions = append([]ActivityObjective(nil), d.Conditions...)
	for i := range d.Conditions {
		c := &d.Conditions[i]
		if len(c.Normal) > 0 {
			c.Normal = cloneActivitySlots(c.Normal)
			for _, p := range activityTaskThemePrizes(d.ID, c.ID, 0) {
				c.Normal = append(c.Normal, []ActivityPrize{p})
			}
		}
		c.Paid = append([]ActivitySlots(nil), c.Paid...)
		for tier := range c.Paid {
			c.Paid[tier] = cloneActivitySlots(c.Paid[tier])
			for _, p := range activityTaskThemePrizes(d.ID, c.ID, int64(tier+1)) {
				c.Paid[tier] = append(c.Paid[tier], []ActivityPrize{p})
			}
		}
	}
	return d
}

func horseTaskRewardDefinition(id int64) ActivityDefinition {
	d := ActivityDefinition{ID: id, Type: 231, Funds: true, Conditions: append([]ActivityObjective(nil), horseTasks.Conditions...)}
	for i := range d.Conditions {
		c := &d.Conditions[i]
		c.Normal = cloneActivitySlots(c.Normal)
		c.Normal = append(c.Normal, []ActivityPrize{{168001, int64(5 + i*2)}})
		c.Paid = append([]ActivitySlots(nil), c.Paid...)
		for tier := range c.Paid {
			c.Paid[tier] = cloneActivitySlots(c.Paid[tier])
			c.Paid[tier] = append(c.Paid[tier], []ActivityPrize{{168001, int64((i + 1) * (tier + 1) * 5)}})
		}
	}
	return d
}
