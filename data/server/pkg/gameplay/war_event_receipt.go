package gameplay

import "shiguang/pkg/storage"

// A durable presentation receipt for rewards already granted by a completed
// field battle. Claiming this receipt never mutates inventory again.
type WarEventReceipt struct {
	Event        int64
	Type         int64
	Win          bool
	Award        *Award
	BeatPlayerID int64
	Time         int64
}

func appendWarEventReceipt(r *storage.Role, receipt WarEventReceipt) error {
	all, err := readPrivate[[]WarEventReceipt](r, "war:event-receipts")
	if err != nil {
		return err
	}
	all = append(all, receipt)
	return writePrivate(r, "war:event-receipts", all)
}
