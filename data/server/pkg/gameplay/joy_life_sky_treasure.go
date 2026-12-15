package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type joySkyTreasure struct{ Period, Draws int64 }

// The configured weighted cycle is also used for actual settlement.
func joySkyTreasureConfig() []any {
	out := []any{}
	for _, prize := range specialActivities.SkyTreasure {
		floor := 1
		if prize.Rare {
			floor = 2
		}
		out = append(out, map[string]any{"activityId": 817, "id": prize.ID, "type": 8, "name": "天外秘藏", "floor": floor, "rewards": fmt.Sprintf("%d=%d", prize.Item, prize.Count), "isHide": false, "sort": prize.ID, "showWeights": prize.Weight, "isNew": false, "round": 1, "desc": "秘藏奖励|珍稀奖励"})
	}
	return out
}
func (e *Engine) JoyLifeSkyTreasureScope(r *storage.Role) (string, error) {
	scope, err := e.JoyLifeSkyChatScope(r, "3-817")
	if err != nil {
		return "", err
	}
	return scope + "/lottery", nil
}
func (e *Engine) JoyLifeSkyTreasureDraw(room, r *storage.Role) (any, error) {
	scope, err := e.JoyLifeSkyTreasureScope(r)
	if err != nil {
		return nil, err
	}
	if room.Account != scope {
		return nil, Deny("treasure membership changed")
	}
	start, end, _ := e.activityPeriod()
	if !e.JoyLifePublished(r) || e.Sec() >= end {
		return nil, Deny("treasure closed")
	}
	st, err := readPrivate[*joySkyTreasure](r, "joy-sky:treasure")
	if err != nil {
		return nil, err
	}
	if st == nil || st.Period != start {
		st = &joySkyTreasure{Period: start}
	}
	if st.Draws < 0 || st.Draws >= 9007199254740990 {
		return nil, Deny("invalid treasure counter")
	}
	if err = Spend(r, 101000, 1); err != nil {
		return nil, err
	}
	st.Draws++
	weight := int64(0)
	for _, row := range specialActivities.SkyTreasure {
		weight += row.Weight
	}
	if weight <= 0 {
		return nil, Deny("treasure configuration unavailable")
	}
	index := (st.Draws - 1) % weight
	var prize specialTreasurePrize
	for _, row := range specialActivities.SkyTreasure {
		if index < row.Weight {
			prize = row
			break
		}
		index -= row.Weight
	}
	big := prize.Rare
	award := NewAward()
	if err = e.Grant(r, award, prize.Item, prize.Count); err != nil {
		return nil, err
	}
	reward := fmt.Sprintf("%d=%d", prize.Item, prize.Count)
	if big {
		h, x := readPrivate[ChatHistory](room, "chat")
		if x != nil {
			return nil, x
		}
		h.Sequence++
		h.Messages = append(h.Messages, ChatMessage{ID: h.Sequence, RoomID: "1005-817", SenderID: r.ID, SendTime: e.Sec() * 1000, Content: fmt.Sprintf("%d|%s", r.ID, reward), ContentType: 1, ExtraParams: []any{}})
		if len(h.Messages) > 100 {
			h.Messages = h.Messages[len(h.Messages)-100:]
		}
		if err = writePrivate(room, "chat", h); err != nil {
			return nil, err
		}
	}
	if err = writePrivate(r, "joy-sky:treasure", st); err != nil {
		return nil, err
	}
	return map[string]any{"reward": reward, "bigReward": big}, nil
}
