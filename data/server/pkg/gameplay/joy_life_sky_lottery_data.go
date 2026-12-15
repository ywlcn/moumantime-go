package gameplay

import "shiguang/pkg/storage"

// The published 817 lottery has one fixed pool. Observing it does not enter
// the civilization, create a draw receipt, consume currency, or select a pool.
func (e *Engine) JoyLifeSkyLotteryData(r *storage.Role) (any, error) {
	if !e.JoyLifePublished(r) {
		return nil, Deny("treasure data locked")
	}
	pool := 0
	for _, raw := range joySkyTreasureConfig() {
		row := raw.(map[string]any)
		typ, ok := row["type"].(int)
		if !ok || typ <= 0 || (pool != 0 && pool != typ) {
			return nil, Deny("treasure fixed pool unavailable")
		}
		pool = typ
	}
	if pool == 0 {
		return nil, Deny("treasure pool unavailable")
	}
	return map[string]any{"userData": map[string]any{"type": int64(pool)}}, nil
}
