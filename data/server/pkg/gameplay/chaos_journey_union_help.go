package gameplay

import "shiguang/pkg/storage"

// ChaosJourneyDetail publishes no recharge conditions or offers. There is no
// payment producer for this instance, so its actual receipt set is empty.
// Do not borrow generic activity receipts or fabricate recharge participants.
func (e *Engine) ChaosJourneyUnionHelp(actor *storage.Role) (any, error) {
	if Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos journey locked")
	}
	return map[string]any{"rechargeUser": []any{}, "getRewardData": []any{}}, nil
}
