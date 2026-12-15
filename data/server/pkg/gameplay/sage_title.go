package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SageTitleAcquisition struct {
	GainTime     int64 `json:"gainTime"`
	ActivityType int64 `json:"activityType"`
}
type SageTitleHistory struct {
	Titles map[int64][]SageTitleAcquisition `json:"titles"`
}

func ReadSageTitleHistory(r *storage.Role) (*SageTitleHistory, error) {
	v, err := readPrivate[*SageTitleHistory](r, "sage:titles")
	if v == nil {
		v = &SageTitleHistory{}
	}
	if v.Titles == nil {
		v.Titles = map[int64][]SageTitleAcquisition{}
	}
	return v, err
}

// Generic server grants are attributed to the original ServerCustom activity.
// Specific activity producers may pass their actual verified activity type.
func (e *Engine) sageTitleItem(id int64, item gameconfig.Row) bool {
	if item == nil || item.N("type") != 8 || item.N("effect") != 0 || item.N("duration_time") <= 0 {
		return false
	}
	for _, title := range e.Config.Tables["LeaderTitle"] {
		if title.N("item") == id && title.N("sage_record") > 0 {
			return true
		}
	}
	return false
}

func (e *Engine) GrantSageTitle(r *storage.Role, a *Award, item, n, source int64) error {
	row := e.Config.Get("Item", item)
	if row == nil || row.N("type") != 8 || row.N("duration_time") <= 0 || n < 1 || n > 10000 || e.Config.Get("ActivityEnum", source) == nil {
		return Deny("unsupported sage title award")
	}
	var tid, kind int64
	for _, title := range e.Config.Tables["LeaderTitle"] {
		if title.N("item") == item && title.N("sage_record") > 0 {
			tid, kind = title.N("tid"), title.N("type")
			break
		}
	}
	if tid == 0 {
		return Deny("unverified title award")
	}
	history, err := ReadSageTitleHistory(r)
	if err != nil {
		return err
	}
	base := max(e.Sec(), Get(r, Key(12003, tid)))
	duration := row.N("duration_time")
	if n > (9007199254740991-base)/duration {
		return Deny("title expiry overflow")
	}
	r.Set(Key(12003, tid), base+n*duration)
	for i := int64(0); i < n; i++ {
		history.Titles[tid] = append(history.Titles[tid], SageTitleAcquisition{GainTime: e.Sec(), ActivityType: source})
	}
	r.Set(Key(3062, kind), Get(r, Key(3062, kind))+n)
	r.Set(Key(7062, tid), Get(r, Key(7062, tid))+n)
	// The native award UI displays type8 using ITEM_COUNT, while actual ownership
	// is represented by LEADER_TITLE_EXPIRED. It is not a usable inventory item.
	a.IDs = append(a.IDs, Key(13005, item))
	a.Counts = append(a.Counts, n)
	return writePrivate(r, "sage:titles", history)
}
