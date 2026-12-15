package gameplay

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
)

//go:embed catalogs/exploration_activity.json
var explorationCatalogJSON []byte

type explorationCatalogData struct {
	Parameters                      map[string]map[string]string
	Cities, Regions, Events, Groups []gameconfig.Row
	Buffs                           []gameconfig.Row
	BuffMaxCount                    int64
	CityBuild                       []struct{ Item, Cost, Experience int64 }
}

var explorationCatalog = func() explorationCatalogData {
	var c explorationCatalogData
	if err := json.Unmarshal(explorationCatalogJSON, &c); err != nil {
		panic(err)
	}
	if c.BuffMaxCount <= 0 || c.BuffMaxCount > 100 {
		panic("invalid chaos buff cap")
	}
	if len(c.CityBuild) != 2 || len(c.Cities) != 10 || len(c.Regions) != 7 || len(c.Buffs) != 16 {
		panic("incomplete exploration catalog")
	}
	for i, row := range c.Cities {
		if row.N("level") != int64(i+1) || row.N("needProcess") <= 0 || row.N("needProcess") > 1000000 || row.N("hpAdd") < 0 {
			panic("invalid chaos city config")
		}
	}
	for _, row := range c.Regions {
		if row.N("energy") <= 0 || row.N("energy") > 1000000 {
			panic("invalid chaos region config")
		}
	}
	for _, rule := range c.CityBuild {
		if rule.Item <= 0 || rule.Cost <= 0 || rule.Cost > 1000000 || rule.Experience <= 0 || rule.Experience > 1000000 {
			panic("invalid chaos city build config")
		}
	}
	return c
}()
var explorationCatalogVersion = fmt.Sprintf("%x", sha256.Sum256(explorationCatalogJSON))[:16]

func explorationParameters(key string) map[string]string {
	out := map[string]string{}
	for k, v := range explorationCatalog.Parameters[key] {
		out[k] = v
	}
	return out
}
func explorationRows(rows []gameconfig.Row) []any {
	out := []any{}
	for _, row := range rows {
		copy := gameconfig.Row{}
		for k, v := range row {
			copy[k] = v
		}
		out = append(out, copy)
	}
	return out
}
func chaosCityConfig(level int64) gameconfig.Row {
	for _, row := range explorationCatalog.Cities {
		if row.N("level") == level {
			return row
		}
	}
	return nil
}
func chaosRegionConfig(id int64) gameconfig.Row {
	for _, row := range explorationCatalog.Regions {
		if row.N("id") == id {
			return row
		}
	}
	return nil
}
