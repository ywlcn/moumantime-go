package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
)

//go:embed catalogs/five_hill.json
var fiveHillCatalogJSON []byte

type fiveHillCatalogBoard struct {
	ID    int64
	Tiles []fiveHillTile
}
type fiveHillSkinBinding struct {
	Boards []int64 `json:"boards"`
	Piece  int64   `json:"piece"`
	Skin   int64   `json:"skin"`
	Mall   int64   `json:"mall"`
}
type fiveHillParameter struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type fiveHillCatalogData struct {
	Version      int64
	Boards       []fiveHillCatalogBoard
	SkinBindings []fiveHillSkinBinding
	Parameters   []fiveHillParameter
}

var fiveHillCatalog = func() fiveHillCatalogData {
	var c fiveHillCatalogData
	if err := json.Unmarshal(fiveHillCatalogJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != fiveHillLocalVersion || len(c.Boards) != 6 {
		panic("invalid FiveHill catalog version/boards")
	}
	events := map[int64]fiveHillTile{}
	tiles := map[int64]bool{}
	for i, board := range c.Boards {
		if board.ID != int64(i+1) || len(board.Tiles) != []int{48, 24, 13, 13, 13, 13}[i] {
			panic("invalid FiveHill board")
		}
		for j, tile := range board.Tiles {
			if tile.ID != board.ID*1000+int64(j) || tile.Event <= 0 || tile.Score < 0 || len(tile.Rewards) == 0 {
				panic(fmt.Sprintf("invalid FiveHill tile %d", tile.ID))
			}
			for _, p := range tile.Rewards {
				if p.Item <= 0 || p.Count <= 0 {
					panic("invalid FiveHill tile reward")
				}
			}
			if old, ok := events[tile.Event]; ok && (old.Kind != tile.Kind || old.Score != tile.Score || !reflect.DeepEqual(old.Rewards, tile.Rewards)) {
				panic("inconsistent shared FiveHill event")
			}
			events[tile.Event], tiles[tile.ID] = tile, true
		}
	}
	for _, board := range c.Boards {
		for _, tile := range board.Tiles {
			if tile.Target > 0 && !tiles[tile.Target] {
				panic("unknown FiveHill portal target")
			}
		}
	}
	return c
}()

func fiveHillTiles(board int64) []fiveHillTile {
	if board < 1 || board > int64(len(fiveHillCatalog.Boards)) {
		return nil
	}
	rows := append([]fiveHillTile(nil), fiveHillCatalog.Boards[board-1].Tiles...)
	for i := range rows {
		rows[i].Rewards = append([]ActivityPrize(nil), rows[i].Rewards...)
	}
	return rows
}
