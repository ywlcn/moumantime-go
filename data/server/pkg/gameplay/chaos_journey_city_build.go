package gameplay

import "shiguang/pkg/storage"

// Local city construction: type 1 costs 1000 wood for one experience;
// type 2 costs one jade for five. Each level requires ten, capped at ten.
func (e *Engine) ChaosJourneyCityBuild(world, actor *storage.Role, activity, kind, count, add int64) (any, error) {
	if activity != 818 || kind < 1 || kind > 2 || count < 1 || count > 10 || add != 0 {
		return nil, Deny("invalid chaos city construction")
	}
	info, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	own := info.(map[string]any)
	if own["tier"].(int64) != 1 {
		return nil, Deny("chaos city roster membership required")
	}
	book, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	city := book.Guilds[own["myUnionId"].(int64)]
	rule := explorationCatalog.CityBuild[kind-1]
	item, cost, exp := rule.Item, rule.Cost, rule.Experience
	maxLevel := int64(len(explorationCatalog.Cities))
	remaining := int64(0)
	for level := city.Level; level < maxLevel; level++ {
		remaining += chaosCityConfig(level).N("needProcess")
	}
	if city.Level >= maxLevel || city.Exp+exp*count > remaining {
		return nil, Deny("chaos city construction exceeds level cap")
	}
	if err = Spend(actor, item, cost*count); err != nil {
		return nil, err
	}
	city.Exp += exp * count
	for city.Level < maxLevel && city.Exp >= chaosCityConfig(city.Level).N("needProcess") {
		city.Exp -= chaosCityConfig(city.Level).N("needProcess")
		city.Level++
	}
	if err = writePrivate(world, chaosJourneyCityKey, book); err != nil {
		return nil, err
	}
	return map[string]any{"cityLevel": city.Level, "cityBuildExp": city.Exp}, nil
}
