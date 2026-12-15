package gameplay

import "shiguang/pkg/storage"

// Instance 819 has no recharge conditions, payment offers, or receipt producer.
// The real receipt sets are empty; this query never creates enrollment or assets.
func (e *Engine) WonderlandUnionHelp(actor *storage.Role) (any, error) {
	if Get(actor, Key(2004, 6160)) == 0 || Get(actor, 1061) <= 0 {
		return nil, Deny("wonderland union help unavailable")
	}
	return map[string]any{"rechargeUser": []any{}, "getRewardData": []any{}}, nil
}
