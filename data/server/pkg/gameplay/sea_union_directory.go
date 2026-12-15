package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (f *SeaUnionFleet) matchView() map[string]any {
	return map[string]any{"uuid": f.UUID, "unionId": f.UnionID, "captain": f.Captain, "guard": f.Guard, "fellowType": f.FellowType, "shipList": f.List, "giant": f.Giant, "serverId": f.ServerID, "endTime": f.EndTime, "battleNum": f.BattleNum, "lastBattleTime": f.LastBattleTime}
}
func (e *Engine) SeaUnionDirectory(shared, unions, r *storage.Role, op string, args gameconfig.Row) (map[string]any, error) {
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, err
	}
	own := registry.ForRole(r.ID)
	list := []map[string]any{}
	for _, f := range fleets {
		if f == nil || f.ServerID != Get(r, 1061) || f.Captain == 0 || len(f.Defense.Giants) == 0 {
			continue
		}
		if g := registry.Guilds[f.UnionID]; g != nil {
			if err = e.seaUnionDepart(f, g); err != nil {
				if IsRefusal(err) {
					continue
				}
				return nil, err
			}
		}
		if f.StartTime == 0 || f.EndTime <= e.Sec()*1000 {
			continue
		}
		if op == "shipRecord" && args["uuid"] == f.UUID {
			return map[string]any{"matchUnionInfo": f.matchView(), "battleList": f.Battles}, writePrivate(shared, seaUnionKey, fleets)
		}
		if own != nil && own.ID == f.UnionID {
			continue
		}
		list = append(list, f.matchView())
	}
	if err = writePrivate(shared, seaUnionKey, fleets); err != nil {
		return nil, err
	}
	if op == "shipRecord" {
		return nil, nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["uuid"].(string) < list[j]["uuid"].(string) })
	n := min(len(list), int(e.Config.Constants.N("SEA_TRADE_MATCH_NUM")))
	if n < 0 {
		n = 0
	}
	return map[string]any{"unionList": list[:n]}, nil
}
func seaUnionBattleRecords(shared *storage.Role, id int64) (any, error) {
	current, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, err
	}
	archive, err := readPrivate[map[string]*SeaUnionFleet](shared, seaUnionArchiveKey)
	if err != nil {
		return nil, err
	}
	out := []SeaBattle{}
	for _, f := range current {
		if f != nil && f.has(id) {
			out = append(out, f.Battles...)
		}
	}
	for _, f := range archive {
		if f != nil && f.has(id) {
			out = append(out, f.Battles...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BattleTime > out[j].BattleTime })
	if len(out) > 20 {
		out = out[:20]
	}
	return map[string]any{"battleList": out}, nil
}
