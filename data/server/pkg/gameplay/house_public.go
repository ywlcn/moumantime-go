package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) PublicHouse(r *storage.Role) (any, error) {
	lv := Get(r, 4300)
	if e.Config.Get("HouseLv", lv) == nil {
		return nil, Deny("invalid public house level")
	}
	items, suits, shows := []map[string]int64{}, []map[string]int64{}, []map[string]int64{}
	scenes := []int64{}
	for _, item := range e.Config.Tables["HouseItem"] {
		id := item.N("tid")
		level := Get(r, Key(1300, id))
		if level <= 0 {
			continue
		}
		if e.houseItemLevel(id, level) == nil {
			return nil, Deny("invalid public furniture level")
		}
		items = append(items, map[string]int64{"tid": id, "lv": level})
	}
	for _, suit := range e.Config.Tables["HouseSuit"] {
		id := suit.N("tid")
		level := Get(r, Key(3300, id))
		if level > 0 {
			suits = append(suits, map[string]int64{"tid": id, "lv": level})
		}
	}
	for _, scene := range e.Config.Tables["HouseScene"] {
		id := scene.N("tid")
		if Get(r, Key(18300, id)) <= 0 {
			continue
		}
		scenes = append(scenes, id)
		for _, raw := range scene.A("slot_list") {
			slot := gameconfig.Number(raw)
			key := id*1000 + slot
			tid := Get(r, Key(2300, key))
			if tid == 0 {
				continue
			}
			item := e.Config.Get("HouseItem", tid)
			if item == nil || item.N("scene") != id || item.N("slot") != slot || Get(r, Key(1300, tid)) <= 0 {
				return nil, Deny("invalid public furniture placement")
			}
			shows = append(shows, map[string]int64{"showKey": key, "tid": tid})
		}
	}
	return map[string]any{"houseLv": lv, "itemList": items, "suitList": suits, "showList": shows, "sceneList": scenes}, nil
}
