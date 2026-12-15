package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampSpeedEscrow struct{ Period int64 }
type SixCampSpeedRecord struct {
	Time         int64 `json:"time" msgpack:"time"`
	SoldierType  int64 `json:"soldierType" msgpack:"soldierType"`
	TileTid      int64 `json:"tileTid" msgpack:"tileTid"`
	OldMoveTime  int64 `json:"oldMoveTime" msgpack:"oldMoveTime"`
	NewMoveTime  int64 `json:"newMoveTime" msgpack:"newMoveTime"`
	SpeedUpCount int64 `json:"speedUpCount" msgpack:"speedUpCount"`
}
type SixCampSpeedRecords struct {
	RecordList []SixCampSpeedRecord `json:"recordList" msgpack:"recordList"`
}

func (e *Engine) sixCampSpeedEscrowSync(actor *storage.Role) error {
	start, _, _ := e.activityPeriod()
	st, err := readPrivate[*SixCampSpeedEscrow](actor, "six-camp:speed-escrow")
	if err != nil {
		return err
	}
	fresh := st == nil
	if st == nil {
		st = &SixCampSpeedEscrow{Period: start}
	}
	changed := false
	if st.Period != start || e.Sec() >= start+6*86400 {
		count := Get(actor, 33147)
		if count > 0 {
			if err = e.Grant(actor, NewAward(), 101000, count); err != nil {
				return err
			}
		}
		actor.Set(33147, 0)
		actor.Set(35147, false)
		changed = st.Period != start || count > 0
		st.Period = start
	}
	if Get(actor, 34147) == 0 {
		actor.Set(34147, 10)
	}
	if (!fresh && !changed) || (fresh && Get(actor, 33147) == 0 && Get(actor, 35147) == 0) {
		return nil
	}
	return writePrivate(actor, "six-camp:speed-escrow", st)
}

func (e *Engine) sixCampMarchRemainingMS(info *SixCampPathInfo) int64 {
	if len(info.PathList) < 2 || info.ArriveMs <= 0 {
		return 0
	}
	n := max(int64(0), info.ArriveMs-e.sixCampNowMS())
	for i := 1; i < len(info.PathList)-1; i++ {
		n += e.sixCampStepMs(info.PathList[i], info.SpeedUpCount)
	}
	return n
}
func (e *Engine) sixCampApplyAutoSpeed(actor *storage.Role, march *SixCampMarch) error {
	if err := e.sixCampSpeedEscrowSync(actor); err != nil {
		return err
	}
	if Get(actor, 35147) == 0 || Get(actor, 33147) <= 0 || march == nil {
		return nil
	}
	info := &march.Info
	old := e.sixCampMarchRemainingMS(info)
	var used int64
	for e.sixCampMarchRemainingMS(info) > Get(actor, 34147)*1000 && Get(actor, 33147) > 0 && info.SpeedUpCount < 10 {
		info.ArriveMs = e.sixCampNowMS() + max(int64(1), (info.ArriveMs-e.sixCampNowMS())/2)
		info.StartMs = e.sixCampNowMS() - (e.sixCampNowMS()-info.StartMs)/2
		info.SpeedUpCount++
		used++
		actor.Set(33147, Get(actor, 33147)-1)
	}
	if used == 0 {
		return nil
	}
	records, err := readPrivate[*SixCampSpeedRecords](actor, "six-camp:auto-speed-records")
	if err != nil {
		return err
	}
	if records == nil {
		records = &SixCampSpeedRecords{}
	}
	record := SixCampSpeedRecord{Time: e.Sec(), SoldierType: info.SoldierType, TileTid: info.PathList[len(info.PathList)-1], OldMoveTime: (old + 999) / 1000, NewMoveTime: (e.sixCampMarchRemainingMS(info) + 999) / 1000, SpeedUpCount: used}
	records.RecordList = append([]SixCampSpeedRecord{record}, records.RecordList...)
	limit := int(e.Config.Constants.N("SIX_CAMP_SPEED_UP_RECORD_NUM"))
	if limit <= 0 {
		limit = 50
	}
	if len(records.RecordList) > limit {
		records.RecordList = records.RecordList[:limit]
	}
	return writePrivate(actor, "six-camp:auto-speed-records", records)
}

func (e *Engine) SixCampAutoSpeed(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp activity locked")
	}
	if op == "backAutoSpeedUp" {
		n := Get(actor, 33147)
		if n <= 0 {
			return nil, Deny("six camp no speed escrow")
		}
		award := NewAward()
		if err := e.Grant(actor, award, 101000, n); err != nil {
			return nil, err
		}
		actor.Set(33147, 0)
		if err := e.sixCampSpeedEscrowSync(actor); err != nil {
			return nil, err
		}
		return map[string]any{"award": award}, nil
	}
	if err := e.sixCampSpeedEscrowSync(actor); err != nil {
		return nil, err
	}
	switch op {
	case "getSpeedUpRecord":
		records, err := readPrivate[*SixCampSpeedRecords](actor, "six-camp:auto-speed-records")
		if err != nil {
			return nil, err
		}
		if records == nil {
			records = &SixCampSpeedRecords{RecordList: []SixCampSpeedRecord{}}
		}
		return records, nil
	case "autoSpeedUp":
		enabled, ok := args["autoSpeedUp"].(bool)
		count, threshold := args.N("count"), args.N("maxMoveTime")
		index := -1
		for i, v := range e.Config.Constants.A("SIX_CAMP_AUTO_SPEEDUP_CHOOSE") {
			if gameconfig.Number(v) == threshold {
				index = i
				break
			}
		}
		if !ok || index < 0 || count < 0 || count > e.Config.Constants.N("SIX_CAMP_SPEEDUP_TIMES_LIMIT")-Get(actor, 33147) {
			return nil, Deny("six camp invalid speed setting")
		}
		if count == 0 && !enabled {
			actor.Set(35147, false)
			actor.Set(34147, threshold)
			actor.Set(11147, index)
			return nil, nil
		}
		start, _, _ := e.activityPeriod()
		if e.Sec() >= start+6*86400 {
			return nil, Deny("six camp speed activity ended")
		}
		v, u, err := e.sixCampPrepare(shared)
		if err != nil {
			return nil, err
		}
		g := u.ForRole(actor.ID)
		if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID || v.Entered[actor.ID] != v.Unions[g.ID].Group {
			return nil, Deny("six camp current entry required")
		}
		if count > 0 {
			if err = Spend(actor, 101000, count); err != nil {
				return nil, err
			}
		}
		actor.Set(33147, Get(actor, 33147)+count)
		actor.Set(35147, enabled)
		actor.Set(34147, threshold)
		actor.Set(11147, index)
		if err = e.sixCampSpeedEscrowSync(actor); err != nil {
			return nil, err
		}
		marches, err := e.sixCampMarches(shared)
		if err != nil {
			return nil, err
		}
		keys := []string{}
		for k, march := range marches.Rows {
			if march.Info.PlayerID == actor.ID && march.UnionID == g.ID {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err = e.sixCampApplyAutoSpeed(actor, marches.Rows[key]); err != nil {
				return nil, err
			}
		}
		return nil, e.saveSixCampMarches(shared, marches)
	}
	return nil, Deny("unsupported six camp speed operation")
}
