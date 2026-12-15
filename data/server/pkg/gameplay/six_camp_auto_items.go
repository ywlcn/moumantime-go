package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampAutoItemRecord struct {
	Time        int64 `json:"time" msgpack:"time"`
	SummonCount int64 `json:"summonCount" msgpack:"summonCount"`
	CostCount   int64 `json:"costCount" msgpack:"costCount"`
}
type SixCampAutoItemRecords struct {
	RecordList []SixCampAutoItemRecord `json:"recordList" msgpack:"recordList"`
}

func (e *Engine) SixCampAutoItems(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp activity locked")
	}
	switch op {
	case "backAutoUseItem":
		count := Get(actor, 14147)
		if count <= 0 {
			return nil, Deny("six camp no deposited items")
		}
		award := NewAward()
		if err := e.Grant(actor, award, 110193, count); err != nil {
			return nil, err
		}
		actor.Set(14147, 0)
		return award, nil
	case "getUseItemRecord":
		records, err := readPrivate[*SixCampAutoItemRecords](actor, "six-camp:auto-item-records")
		if err != nil {
			return nil, err
		}
		if records == nil {
			records = &SixCampAutoItemRecords{RecordList: []SixCampAutoItemRecord{}}
		}
		return records, nil
	case "autoUseItem":
		enabled, ok := args["autoUseItem"].(bool)
		count := args.N("count")
		if !ok || count < 0 || count > 9007199254740991 || Get(actor, 14147) > 9007199254740991-count {
			return nil, Deny("six camp invalid automatic item deposit")
		}
		// Turning consumption off is always available, including after leaving a guild.
		if count == 0 && !enabled {
			actor.Set(48147, false)
			return nil, nil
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
			if err = Spend(actor, 110193, count); err != nil {
				return nil, err
			}
		}
		actor.Set(14147, Get(actor, 14147)+count)
		actor.Set(48147, enabled)
		if err = e.SixCampProjectTiles(shared, actor, nil); err != nil {
			return nil, err
		}
		if err = e.SixCampMilitarySync(actor); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return nil, Deny("unsupported six camp automatic item operation")
}

// Local rule: one deposited cavalry item replaces one missing troop after
// natural reserves are used. Only currently eligible home auto-summon kinds
// consume items; no item is spent merely for enabling the setting.
func (e *Engine) sixCampConsumeAutoItems(actor *storage.Role, kinds []int64) error {
	if Get(actor, 48147) == 0 || Get(actor, 14147) <= 0 {
		return nil
	}
	var spent int64
	for _, kind := range kinds {
		count := min(Get(actor, 14147), max(int64(0), Get(actor, Key(23147, kind))-Get(actor, Key(19147, kind))))
		if count == 0 {
			continue
		}
		actor.Set(14147, Get(actor, 14147)-count)
		actor.Set(Key(19147, kind), Get(actor, Key(19147, kind))+count)
		spent += count
	}
	if spent == 0 {
		return nil
	}
	records, err := readPrivate[*SixCampAutoItemRecords](actor, "six-camp:auto-item-records")
	if err != nil {
		return err
	}
	if records == nil {
		records = &SixCampAutoItemRecords{}
	}
	records.RecordList = append([]SixCampAutoItemRecord{{Time: e.Sec(), SummonCount: spent, CostCount: spent}}, records.RecordList...)
	if len(records.RecordList) > 50 {
		records.RecordList = records.RecordList[:50]
	}
	return writePrivate(actor, "six-camp:auto-item-records", records)
}
