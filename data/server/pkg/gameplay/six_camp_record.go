package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampMapRecord struct {
	AtMS  int64              `json:"atMS" msgpack:"atMS"`
	InfoL []map[string]int64 `json:"infoL" msgpack:"infoL"`
}
type SixCampMapRecords struct {
	List []SixCampMapRecord `json:"list" msgpack:"list"`
}

// Keep bounded full snapshots: truncation never leaves replay depending on a
// discarded delta. Older deployments start from current real ownership only.
func (e *Engine) sixCampRecordSnapshot(shared, actor *storage.Role, atMS int64) error {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil {
		return Deny("six camp group required")
	}
	group := v.Unions[g.ID].Group
	key := fmt.Sprintf("six-camp:map-record:%d:%d", v.Period, group)
	records, err := readPrivate[*SixCampMapRecords](shared, key)
	if err != nil {
		return err
	}
	if records == nil {
		records = &SixCampMapRecords{List: []SixCampMapRecord{}}
	}
	tiles, _, err := e.sixCampTiles(v, u, group)
	if err != nil {
		return err
	}
	if err = e.SixCampProjectTiles(shared, actor, tiles); err != nil {
		return err
	}
	info := []map[string]int64{}
	for _, raw := range tiles {
		r := gameconfig.Row(raw.(map[string]any))
		info = append(info, map[string]int64{"tile": r.N("tileTid"), "camp": r.N("camp")})
	}
	records.List = append(records.List, SixCampMapRecord{AtMS: atMS, InfoL: info})
	if len(records.List) > 64 {
		records.List = records.List[len(records.List)-64:]
	}
	return writePrivate(shared, key, records)
}

func (e *Engine) SixCampRecordData(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID || args.N("floorId") != 10000 || args.N("groupId") != v.Unions[g.ID].Group {
		return nil, Deny("six camp record group ownership")
	}
	key := fmt.Sprintf("six-camp:map-record:%d:%d", v.Period, v.Unions[g.ID].Group)
	records, err := readPrivate[*SixCampMapRecords](shared, key)
	if err != nil {
		return nil, err
	}
	if records == nil {
		if err = e.sixCampRecordSnapshot(shared, actor, e.Sec()*1000); err != nil {
			return nil, err
		}
		records, err = readPrivate[*SixCampMapRecords](shared, key)
		if err != nil {
			return nil, err
		}
	}
	_, camps, err := e.sixCampTiles(v, u, v.Unions[g.ID].Group)
	if err != nil {
		return nil, err
	}
	return map[string]any{"list": records.List, "campInfoList": camps}, nil
}
