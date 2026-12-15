package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// SeaGoldRechargePreview displays the original configured package contents.
// It does not fulfill a purchase, grant cargo, or synthesize recharge receipts.
func (e *Engine) SeaGoldRechargePreview(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 6141)) == 0 || Get(r, Key(2004, 6143)) == 0 {
		return nil, Deny("gold fleet locked")
	}
	row := e.Config.Get("MallConfig", 140003810)
	if row == nil || row.N("shopType") != 914 {
		return nil, Deny("gold fleet package unavailable")
	}
	reward, ok := row["reward"].(string)
	if !ok || reward == "" {
		return nil, Deny("gold fleet package reward unavailable")
	}
	a := NewAward()
	for _, pair := range strings.Split(reward, "|") {
		parts := strings.Split(pair, "=")
		if len(parts) != 2 {
			return nil, Deny("invalid gold fleet package reward")
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || id <= 0 || e.Config.Get("Item", id) == nil {
			return nil, Deny("invalid gold fleet package item")
		}
		count, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || count <= 0 || count > 9007199254740991 {
			return nil, Deny("invalid gold fleet package quantity")
		}
		a.IDs = append(a.IDs, Key(13005, id))
		a.Counts = append(a.Counts, count)
	}
	return a, nil
}
