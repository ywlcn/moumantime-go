package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// The independent local type-227 instance is deliberately not advertised until
// its map, battles and remaining entry dependencies are implemented.
const SixCampPeakActivityID int64 = 815

type SixCampPeakUnion struct {
	UnionID    int64   `json:"unionId" msgpack:"unionId"`
	ServerID   int64   `json:"serverId"`
	BuildValue int64   `json:"buildValue"`
	Members    []int64 `json:"members"`
}
type SixCampPeakImperialRecord struct {
	CityTid    int64 `json:"cityTid" msgpack:"cityTid"`
	UnionID    int64 `json:"unionId" msgpack:"unionId"`
	PlayerID   int64 `json:"playerId" msgpack:"playerId"`
	OccupyTime int64 `json:"occupyTime" msgpack:"occupyTime"`
}
type SixCampPeakWorld struct {
	ImperialSettledAt int64
	Period            int64
	FrozenAt          int64
	Candidates        []SixCampPeakUnion
	Records           []SixCampPeakImperialRecord
}

// Missing original matching rules are simulated locally: live guild build value
// ranks candidates; first twelve lock ten minutes before Tuesday preparation.
// No original qualifying championships have been produced, so the direct-entry
// list is genuinely empty. The roster is not imported from normal type-147 state.
func (e *Engine) SixCampPeakBootstrap(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampPeakActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp peak locked")
	}
	if op != "playerBaseData" && op != "getPeakCampJoinList" && op != "getImperialRecord" {
		return nil, Deny("unknown six camp peak bootstrap")
	}
	start, _, _ := e.activityPeriod()
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	st, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	if st == nil || st.Period != start {
		st = &SixCampPeakWorld{Period: start, Candidates: []SixCampPeakUnion{}, Records: []SixCampPeakImperialRecord{}}
	}
	if st.FrozenAt == 0 {
		st.Candidates = []SixCampPeakUnion{}
		for id, g := range u.Guilds {
			if len(g.Members) == 0 {
				continue
			}
			members := []int64{}
			for id := range g.Members {
				members = append(members, id)
			}
			sort.Slice(members, func(i, j int) bool { return members[i] < members[j] })
			// Preserve a guild's recorded origin; legacy guilds can use an actual
			// member's server, with the deployment server as the final fallback.
			serverID := e.UnionServerID(g)
			if _, member := g.Members[actor.ID]; g.ServerID == 0 && member && Get(actor, 1061) > 0 {
				serverID = Get(actor, 1061)
			}
			st.Candidates = append(st.Candidates, SixCampPeakUnion{UnionID: id, ServerID: serverID, BuildValue: g.BuildValue, Members: members})
		}
		sort.Slice(st.Candidates, func(i, j int) bool {
			a, b := st.Candidates[i], st.Candidates[j]
			if a.BuildValue != b.BuildValue {
				return a.BuildValue > b.BuildValue
			}
			return a.UnionID < b.UnionID
		})
		if e.Sec() >= start+86400-600 {
			st.FrozenAt = e.Sec()
		}
	}
	if err = writePrivate(shared, "six-camp-peak:world", st); err != nil {
		return nil, err
	}
	if op == "getImperialRecord" {
		records := append([]SixCampPeakImperialRecord{}, st.Records...)
		sort.Slice(records, func(i, j int) bool {
			if records[i].OccupyTime != records[j].OccupyTime {
				return records[i].OccupyTime > records[j].OccupyTime
			}
			return records[i].CityTid < records[j].CityTid
		})
		return map[string]any{"records": records}, nil
	}
	if op == "getPeakCampJoinList" {
		list := []any{}
		for _, c := range st.Candidates {
			list = append(list, map[string]any{"unionId": c.UnionID, "serverId": c.ServerID})
		}
		return map[string]any{"qualifiedList": []any{}, "candidateList": list}, nil
	}
	out := map[string]any{"floorGroupList": []any{}, "unionPosition": int64(0), "floor": int64(0), "group": int64(0), "qualificationType": int64(0), "promotionLimit": int64(12), "selfRank": int64(0), "unionId": int64(0), "hero": int64(0), "lastFloor": int64(0), "lastGroup": int64(0), "openHigh": false, "bloc": int64(0)}
	out["top3Union"] = []any{}
	out["canWorship"] = false
	own := u.ForRole(actor.ID)
	if own == nil {
		return out, nil
	}
	out["unionId"] = own.ID
	for i, c := range st.Candidates {
		if c.UnionID != own.ID {
			continue
		}
		eligible := st.FrozenAt == 0
		for _, id := range c.Members {
			if id == actor.ID {
				eligible = true
			}
		}
		if !eligible {
			break
		}
		out["qualificationType"] = int64(2)
		out["selfRank"] = int64(i + 1)
		out["unionPosition"] = int64(2)
		if i < 12 && e.Sec() >= start+86400 {
			out["floor"] = int64(10000)
			out["group"] = e.GroupID()
			out["floorGroupList"] = []any{map[string]any{"floorId": int64(10000), "groupCount": int64(1)}}
		}
		if own.Leader == actor.ID {
			out["unionPosition"] = int64(1)
		}
		break
	}
	return out, nil
}
