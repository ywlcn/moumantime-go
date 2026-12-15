package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
)

//go:embed catalogs/zhuolu_equipment.json
var zhuoluEquipmentJSON []byte

var zhuoluEquipment = func() struct {
	TypeWeights []int64          `json:"typeWeights"`
	Weapons     []gameconfig.Row `json:"weapons"`
} {
	var catalog struct {
		TypeWeights []int64          `json:"typeWeights"`
		Weapons     []gameconfig.Row `json:"weapons"`
	}
	if err := json.Unmarshal(zhuoluEquipmentJSON, &catalog); err != nil {
		panic(err)
	}
	if len(catalog.TypeWeights) != 3 || len(catalog.Weapons) == 0 {
		panic("invalid Zhuolu equipment catalog")
	}
	for _, w := range catalog.TypeWeights {
		if w <= 0 {
			panic("invalid Zhuolu type weight")
		}
	}
	seen := map[int64]bool{}
	for _, row := range catalog.Weapons {
		levels := row.A("dropLevel")
		if seen[row.N("id")] || row.N("id") <= 0 || row.N("type") < 1 || row.N("type") > 3 || row.N("effectType") != 1 || row.N("effectDirection") < 1 || row.N("effectDirection") > 4 || row.N("weight") <= 0 || len(levels) != 2 || gameconfig.Number(levels[0]) < 1 || gameconfig.Number(levels[1]) < gameconfig.Number(levels[0]) {
			panic(fmt.Sprintf("invalid Zhuolu equipment %d", row.N("id")))
		}
		seen[row.N("id")] = true
	}
	return catalog
}()

func zhuoluWeapons() []gameconfig.Row {
	rows := make([]gameconfig.Row, 0, len(zhuoluEquipment.Weapons))
	for _, source := range zhuoluEquipment.Weapons {
		row := gameconfig.Row{}
		for k, v := range source {
			row[k] = v
		}
		row["dropLevel"] = append([]any(nil), source.A("dropLevel")...)
		rows = append(rows, row)
	}
	return rows
}

func zhuoluEquipmentCandidates(kind, level int64) ([]gameconfig.Row, []int64) {
	rows, weights := []gameconfig.Row{}, []int64{}
	for _, row := range zhuoluEquipment.Weapons {
		span := row.A("dropLevel")
		if row.N("type") == kind && level >= gameconfig.Number(span[0]) && level <= gameconfig.Number(span[1]) {
			rows, weights = append(rows, row), append(weights, row.N("weight"))
		}
	}
	return rows, weights
}
