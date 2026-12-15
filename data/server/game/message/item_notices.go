package message

import (
	"encoding/json"
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

// The native rune consumer concatenates its payload, whereas the ploy consumer
// upserts one JSON-encoded item. Keep these events after the authoritative full
// snapshot: an empty rune delta refreshes red dots without duplicating stones.
func runeGainNotice(before string, after gameplay.RuneData) []proto.Push {
	var old gameplay.RuneData
	if before != "" && json.Unmarshal([]byte(before), &old) != nil {
		return nil
	}
	ids := make(map[int64]bool, len(old.Stones))
	for _, stone := range old.Stones {
		ids[stone.ID] = true
	}
	for _, stone := range after.Stones {
		if !ids[stone.ID] {
			return []proto.Push{{Sequence: -3, OpCode: 20470002, Data: []gameplay.RuneStoneInfo{}}}
		}
	}
	return nil
}

func ployGainNotices(before string, after []gameplay.PloyInfo) []proto.Push {
	old := map[int64]map[int64]int64{}
	if before != "" && json.Unmarshal([]byte(before), &old) != nil {
		return nil
	}
	var out []proto.Push
	for _, item := range after {
		for _, level := range item.LevelCntData {
			if level.Count > old[item.Tid][level.Level] {
				data, _ := json.Marshal(item)
				out = append(out, proto.Push{Sequence: -3, OpCode: 50050002, Data: string(data)})
				break
			}
		}
	}
	return out
}
