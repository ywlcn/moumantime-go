package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampPeakSpeedDeposit struct {
	Period, Count, Threshold, Index int64
	Enabled                         bool
	Records                         []SixCampSpeedRecord
}

func (e *Engine) sixCampPeakSpeedDeposit(actor *storage.Role) (*SixCampPeakSpeedDeposit, error) {
	v, err := readPrivate[*SixCampPeakSpeedDeposit](actor, "six-camp-peak:auto-speed")
	if err != nil {
		return nil, err
	}
	if v == nil {
		v = &SixCampPeakSpeedDeposit{Threshold: 10, Records: []SixCampSpeedRecord{}}
	}
	if v.Count < 0 || v.Count > e.Config.Constants.N("SIX_CAMP_SPEEDUP_TIMES_LIMIT") {
		return nil, Deny("invalid peak speed escrow")
	}
	return v, nil
}

// Reconcile only an existing escrow; never initialize participation or alter 812.
func (e *Engine) SixCampPeakSpeedRefund(actor *storage.Role) error {
	if len(actor.Data["six-camp-peak:auto-speed"]) == 0 {
		return nil
	}
	v, err := e.sixCampPeakSpeedDeposit(actor)
	if err != nil {
		return err
	}
	start, _, _ := e.activityPeriod()
	if v.Period == start && e.Sec() < start+144*3600 {
		return nil
	}
	if v.Count == 0 && !v.Enabled {
		return nil
	}
	if v.Count > 0 {
		if err = e.Grant(actor, NewAward(), 101000, v.Count); err != nil {
			return err
		}
	}
	v.Count = 0
	v.Enabled = false
	return writePrivate(actor, "six-camp-peak:auto-speed", v)
}
func (e *Engine) sixCampPeakApplySpeed(actor *storage.Role, march *SixCampMarch) error {
	if err := e.SixCampPeakSpeedRefund(actor); err != nil {
		return err
	}
	v, err := e.sixCampPeakSpeedDeposit(actor)
	if err != nil {
		return err
	}
	if march == nil || !v.Enabled || v.Count <= 0 || v.Period != march.Period {
		return nil
	}
	info := &march.Info
	if len(info.PathList) < 2 || info.ArriveMs <= e.sixCampNowMS() {
		return nil
	}
	old := e.sixCampMarchRemainingMS(info)
	used := int64(0)
	for e.sixCampMarchRemainingMS(info) > v.Threshold*1000 && v.Count > 0 && info.SpeedUpCount < 10 {
		info.ArriveMs = e.sixCampNowMS() + max(int64(1), (info.ArriveMs-e.sixCampNowMS())/2)
		info.StartMs = e.sixCampNowMS() - (e.sixCampNowMS()-info.StartMs)/2
		info.SpeedUpCount++
		v.Count--
		used++
	}
	if used == 0 {
		return nil
	}
	v.Records = append([]SixCampSpeedRecord{{Time: e.Sec(), SoldierType: info.SoldierType, TileTid: info.PathList[len(info.PathList)-1], OldMoveTime: (old + 999) / 1000, NewMoveTime: (e.sixCampMarchRemainingMS(info) + 999) / 1000, SpeedUpCount: used}}, v.Records...)
	limit := int(e.Config.Constants.N("SIX_CAMP_SPEED_UP_RECORD_NUM"))
	if limit <= 0 {
		limit = 50
	}
	if len(v.Records) > limit {
		v.Records = v.Records[:limit]
	}
	return writePrivate(actor, "six-camp-peak:auto-speed", v)
}
func (e *Engine) SixCampPeakAutoSpeed(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 815 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("peak speed activity locked")
	}
	v, err := e.sixCampPeakSpeedDeposit(actor)
	if err != nil {
		return nil, err
	}
	switch op {
	case "getSpeedUpRecord":
		return &SixCampSpeedRecords{RecordList: v.Records}, nil
	case "backAutoSpeedUp":
		if v.Count <= 0 {
			return nil, Deny("peak speed escrow empty")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, v.Count); err != nil {
			return nil, err
		}
		v.Count = 0
		if err = writePrivate(actor, "six-camp-peak:auto-speed", v); err != nil {
			return nil, err
		}
		return map[string]any{"award": award}, nil
	case "autoSpeedUp":
		enabled, ok := args["autoSpeedUp"].(bool)
		count, threshold := args.N("count"), args.N("maxMoveTime")
		index := int64(-1)
		for i, x := range e.Config.Constants.A("SIX_CAMP_AUTO_SPEEDUP_CHOOSE") {
			if gameconfig.Number(x) == threshold {
				index = int64(i)
				break
			}
		}
		if !ok || index < 0 || count < 0 || count > e.Config.Constants.N("SIX_CAMP_SPEEDUP_TIMES_LIMIT")-v.Count {
			return nil, Deny("invalid peak speed setting")
		}
		if count == 0 && !enabled {
			v.Enabled = false
			v.Threshold = threshold
			v.Index = index
			return nil, writePrivate(actor, "six-camp-peak:auto-speed", v)
		}
		if err = e.SixCampPeakSpeedRefund(actor); err != nil {
			return nil, err
		}
		v, err = e.sixCampPeakSpeedDeposit(actor)
		if err != nil {
			return nil, err
		}
		if _, err = e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": e.GroupID()}); err != nil {
			return nil, err
		}
		start, _, _ := e.activityPeriod()
		if e.Sec() < start+24*3600 || e.Sec() >= start+144*3600 {
			return nil, Deny("peak speed active phase required")
		}
		if count > 0 {
			if err = Spend(actor, 101000, count); err != nil {
				return nil, err
			}
		}
		v.Period = start
		v.Count += count
		v.Enabled = enabled
		v.Threshold = threshold
		v.Index = index
		if err = writePrivate(actor, "six-camp-peak:auto-speed", v); err != nil {
			return nil, err
		}
		world, err := e.sixCampPeakMap(shared)
		if err != nil {
			return nil, err
		}
		keys := []string{}
		for k, m := range world.Marches {
			if m.Account == actor.Account && m.Info.PlayerID == actor.ID && m.Period == start {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err = e.sixCampPeakApplySpeed(actor, world.Marches[k]); err != nil {
				return nil, err
			}
		}
		return nil, writePrivate(shared, "six-camp-peak:map", world)
	}
	return nil, Deny("unsupported peak speed operation")
}
