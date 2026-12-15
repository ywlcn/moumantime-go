package gameplay

import (
	"encoding/json"
	"fmt"
)

// Local rules are versioned so persisted journeys never silently change maps.
const fiveHillLocalVersion int64 = 1

type fiveHillTile struct {
	ID, Event, Kind, Target, Score int64
	Rewards                        []ActivityPrize
}

func FiveHillLocalDefinition() ActivityDefinition {
	return activityDefinitionByID(FiveHillActivityID)
}

func (e *Engine) ApplyFiveHillLocalDetail(d ActivityDefinition, detail map[string]any) {
	if d.ID != FiveHillActivityID {
		return
	}
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	boards, maps, events := []any{}, []any{}, []any{}
	seen := map[int64]bool{}
	for b := int64(1); b <= 6; b++ {
		row := e.Config.Get("FiveHill", b)
		name := fmt.Sprint(row["show_name"])
		if name == "<nil>" {
			name = fmt.Sprintf("五岳地图%d", b)
		}
		boards = append(boards, map[string]any{"id": b, "boardType": b, "boardName": name})
		for _, t := range fiveHillTiles(b) {
			param := "0"
			if t.Target > 0 {
				param = fmt.Sprint(t.Target)
			}
			if t.Kind == 2 {
				param = "300"
			}
			if t.Kind == 11 {
				param = "1111"
			}
			if t.Kind == 14 || t.Kind == 15 {
				param = "+10"
			}
			maps = append(maps, map[string]any{"id": t.ID, "eventId": t.Event, "levelParam": "10|30|60"})
			if seen[t.Event] {
				continue
			}
			seen[t.Event] = true
			events = append(events, map[string]any{"id": t.Event, "eventId": t.Event, "level": 1, "type": t.Kind, "eventParam": param, "score": t.Score, "reward": activityPrizeString(t.Rewards, "|")})
		}
	}
	raw, _ := json.Marshal(map[string]any{"maps": maps, "boards": boards, "events": events})
	dc["uniqueConfig"] = string(raw)
	for _, raw := range cc["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		row["param"] = "5|0|0|0"
		if row["id"] == int64(863002) {
			row["param"] = "2|0|0|0"
		}
	}
	params := []any{}
	for _, p := range fiveHillCatalog.Parameters {
		params = append(params, map[string]any{"param": p.Key, "value": p.Value})
	}
	cc["paramConfig"] = params
}
