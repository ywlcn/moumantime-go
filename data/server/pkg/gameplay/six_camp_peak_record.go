package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) sixCampPeakRecordSnapshot(v *SixCampPeakMapState, m *SixCampPeakMilitary, at int64) error {
	info := []map[string]int64{}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") != 2 {
			continue
		}
		id := row.N("tid")
		canonical, er := e.sixCampPeakCanonicalTile(id)
		if er != nil {
			return er
		}
		camp := m.TileCamps[id]
		if tile := v.Tiles[canonical]; tile != nil {
			camp = tile.Camp
		}
		info = append(info, map[string]int64{"tile": id, "camp": camp})
	}
	sort.Slice(info, func(i, j int) bool { return info[i]["tile"] < info[j]["tile"] })
	v.MapRecords = append(v.MapRecords, SixCampMapRecord{AtMS: at, InfoL: info})
	if len(v.MapRecords) > 64 {
		v.MapRecords = v.MapRecords[len(v.MapRecords)-64:]
	}
	return nil
}
func (e *Engine) SixCampPeakRecordData(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 815 || args.N("floorId") != 10000 || args.N("groupId") != e.GroupID() {
		return nil, Deny("invalid peak record group")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Entered[actor.ID].Union != g.ID {
		return nil, Deny("peak record actual entry required")
	}
	_, err = e.SixCampPeakMapCommand(shared, actor, nil, "ping", args)
	if err != nil {
		return nil, err
	}
	v, err = e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	if len(v.MapRecords) == 0 {
		if err = e.sixCampPeakRecordSnapshot(v, m, e.sixCampNowMS()); err != nil {
			return nil, err
		}
		if err = writePrivate(shared, "six-camp-peak:map", v); err != nil {
			return nil, err
		}
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	if roster == nil {
		return nil, Deny("peak frozen roster missing")
	}
	camps := []any{}
	for i, c := range roster.Candidates {
		if i >= 12 {
			break
		}
		guild := u.Guilds[c.UnionID]
		if guild == nil || len(guild.Members) == 0 {
			continue
		}
		kind := int64(101 + i)
		camps = append(camps, map[string]any{"type": kind, "unionId": guild.ID, "unionName": guild.Name, "name": guild.Name, "flag": guild.Flag, "leaderId": guild.Leader, "score": int64(0)})
	}
	return map[string]any{"list": v.MapRecords, "campInfoList": camps}, nil
}
