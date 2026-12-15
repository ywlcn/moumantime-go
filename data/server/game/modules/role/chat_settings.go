package role

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"strconv"
)

// The client allocates an array of cntChatList and writes at order-1.
// Validate the whole new order after a batch, so removal plus renumbering works.
func validateChatOrder(r *storage.Role) error {
	orders := map[int64]bool{}
	for raw := range r.Attributes {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id%100000 != 4148 {
			continue
		}
		order := gameplay.Get(r, id)
		if order == 0 {
			continue
		}
		if order < 1 || order > 200 || orders[order] {
			return gameplay.Deny("invalid private chat list ordering")
		}
		orders[order] = true
	}
	for i := int64(1); i <= int64(len(orders)); i++ {
		if !orders[i] {
			return gameplay.Deny("private chat list ordering has gaps")
		}
	}
	return nil
}
