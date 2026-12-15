package gameplay

import "shiguang/pkg/storage"

// LotterySelectType selects an advertised pool. The current 817 definition has
// one pool; selecting a type absent from that definition must never succeed.
func (e *Engine) LotterySelectType(r *storage.Role, id, typ int64) (any, error) {
	if id != JoyLifeCivilizationAgainActivityID {
		return nil, Deny("unsupported lottery activity")
	}
	data, err := e.JoyLifeSkyLotteryData(r)
	if err != nil {
		return nil, err
	}
	_, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		return nil, Deny("lottery selection closed")
	}
	pool := data.(map[string]any)["userData"].(map[string]any)["type"].(int64)
	if typ != pool {
		return nil, Deny("lottery pool unavailable")
	}
	if err := writePrivate(r, "lottery:selected:817", typ); err != nil {
		return nil, err
	}
	return data, nil
}
