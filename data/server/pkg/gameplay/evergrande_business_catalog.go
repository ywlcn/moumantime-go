package gameplay

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalogs/evergrande_business.json
var evergrandeBusinessCatalogJSON []byte

var evergrandeBusinessCatalog = func() struct {
	Version, QualityWord, EstateValuePerLevel, CompletedValuePercent      int64
	CustomerNames, NPCs, LocationWords, BuyQuotePercent, SellQuotePercent []int64
} {
	var c struct {
		Version, QualityWord, EstateValuePerLevel, CompletedValuePercent      int64
		CustomerNames, NPCs, LocationWords, BuyQuotePercent, SellQuotePercent []int64
	}
	if err := json.Unmarshal(evergrandeBusinessCatalogJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || c.QualityWord <= 0 || c.EstateValuePerLevel <= 0 || c.CompletedValuePercent <= 0 || len(c.BuyQuotePercent) != 3 || len(c.SellQuotePercent) != 3 {
		panic("invalid evergrande business catalog")
	}
	for _, pool := range [][]int64{c.CustomerNames, c.NPCs, c.LocationWords, c.BuyQuotePercent, c.SellQuotePercent} {
		if len(pool) == 0 {
			panic("empty evergrande business pool")
		}
		for _, id := range pool {
			if id <= 0 {
				panic("invalid evergrande business pool entry")
			}
		}
	}
	return c
}()

func evergrandeBusinessChoice(pool []int64, actor, round int64) int64 {
	return pool[(uint64(actor)+uint64(round))%uint64(len(pool))]
}
