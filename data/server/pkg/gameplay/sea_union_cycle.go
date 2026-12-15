package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const seaUnionArchiveKey = "sea:union:archive"

// Local daily cycle retains all unsettled cargo and captain donations by UUID.
func (e *Engine) seaUnionRoll(shared *storage.Role, f *SeaUnionFleet) (*SeaUnionFleet, error) {
	if f.EndTime == 0 || e.Sec()*1000 < f.EndTime || e.Sec()/86400 <= f.PrepareTime/1000/86400 {
		return f, nil
	}
	archives, err := readPrivate[map[string]*SeaUnionFleet](shared, seaUnionArchiveKey)
	if err != nil {
		return nil, err
	}
	if archives == nil {
		archives = map[string]*SeaUnionFleet{}
	}
	archives[f.UUID] = f
	if err = writePrivate(shared, seaUnionArchiveKey, archives); err != nil {
		return nil, err
	}
	return &SeaUnionFleet{UUID: fmt.Sprintf("union-%d-%d", f.UnionID, e.Sec()), UnionID: f.UnionID, List: []*SeaUnionSlot{}, Donate: map[int64]int64{}}, nil
}

func seaUnionOutstanding(shared *storage.Role, id int64) (*SeaUnionFleet, error) {
	archives, err := readPrivate[map[string]*SeaUnionFleet](shared, seaUnionArchiveKey)
	if err != nil {
		return nil, err
	}
	var oldest *SeaUnionFleet
	for _, f := range archives {
		if f == nil || ((f.Shares[id] == nil || f.Claimed[id]) && !(f.Captain == id && f.Pending > 0)) {
			continue
		}
		if oldest == nil || f.EndTime < oldest.EndTime || (f.EndTime == oldest.EndTime && f.UUID < oldest.UUID) {
			oldest = f
		}
	}
	return oldest, nil
}
