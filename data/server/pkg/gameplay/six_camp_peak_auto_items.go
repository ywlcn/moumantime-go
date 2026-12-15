package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// The escrow survives period rollover; only the consumption permission expires.
type SixCampPeakItemDeposit struct {
	Period, Count int64
	Enabled       bool
	Records       []SixCampAutoItemRecord
}

func (e *Engine) sixCampPeakItemDeposit(actor *storage.Role) (*SixCampPeakItemDeposit, error) {
	v, err := readPrivate[*SixCampPeakItemDeposit](actor, "six-camp-peak:auto-items")
	if err != nil {
		return nil, err
	}
	if v == nil {
		v = &SixCampPeakItemDeposit{Records: []SixCampAutoItemRecord{}}
	}
	if v.Count < 0 || v.Count > 9007199254740991 {
		return nil, Deny("invalid peak item escrow")
	}
	return v, nil
}
func (e *Engine) SixCampPeakAutoItems(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 815 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("peak item activity locked")
	}
	v, err := e.sixCampPeakItemDeposit(actor)
	if err != nil {
		return nil, err
	}
	switch op {
	case "getUseItemRecord":
		return &SixCampAutoItemRecords{RecordList: v.Records}, nil
	case "backAutoUseItem":
		if v.Count <= 0 {
			return nil, Deny("peak item escrow empty")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 110193, v.Count); err != nil {
			return nil, err
		}
		v.Count = 0
		if err = writePrivate(actor, "six-camp-peak:auto-items", v); err != nil {
			return nil, err
		}
		return award, nil
	case "autoUseItem":
		enabled, ok := args["autoUseItem"].(bool)
		count := args.N("count")
		if !ok || count < 0 || count > 9007199254740991-v.Count {
			return nil, Deny("invalid peak item deposit")
		}
		if count == 0 && !enabled {
			v.Enabled = false
			return nil, writePrivate(actor, "six-camp-peak:auto-items", v)
		}
		if _, err = e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": e.GroupID()}); err != nil {
			return nil, err
		}
		start, _, _ := e.activityPeriod()
		if e.Sec() < start+24*3600 || e.Sec() >= start+144*3600 {
			return nil, Deny("peak item active phase required")
		}
		if count > 0 {
			if err = Spend(actor, 110193, count); err != nil {
				return nil, err
			}
		}
		v.Period = start
		v.Count += count
		v.Enabled = enabled
		return nil, writePrivate(actor, "six-camp-peak:auto-items", v)
	}
	return nil, Deny("unknown peak item operation")
}

// Local rule follows the configured one item = one missing soldier; natural reserves first.
func (e *Engine) sixCampPeakConsumeItems(m *SixCampPeakMilitary, actor *storage.Role, kinds []int64, at int64) error {
	v, err := e.sixCampPeakItemDeposit(actor)
	if err != nil {
		return err
	}
	if !v.Enabled || v.Period != m.Period || v.Count == 0 || at < m.Period+24*3600 || at >= m.Period+144*3600 {
		return nil
	}
	var used int64
	for _, k := range kinds {
		t := m.Troops[k]
		n := min(v.Count, t.Max-t.Count)
		if n > 0 {
			if t.Count == 0 {
				t.ArrivedAt = at
			}
			t.Count += n
			v.Count -= n
			used += n
		}
	}
	if used == 0 {
		return nil
	}
	v.Records = append([]SixCampAutoItemRecord{{Time: at, SummonCount: used, CostCount: used}}, v.Records...)
	if len(v.Records) > 50 {
		v.Records = v.Records[:50]
	}
	return writePrivate(actor, "six-camp-peak:auto-items", v)
}
