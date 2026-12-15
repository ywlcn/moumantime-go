package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// The local faction rank uses the same bounded participants and allocation as jobs.
func (e *Engine) JoyLifeSkyFactionRank(world, actor *storage.Role, roles map[string]*storage.Role, tid, partition int64) (any, []string, error) {
	if tid != 1203 || partition != 0 {
		return nil, nil, Deny("civilization faction rank unavailable")
	}
	p, err := e.joyCivilState(actor, 817, false)
	if err != nil {
		return nil, nil, err
	}
	if p == nil {
		return nil, nil, Deny("enter civilization first")
	}
	_, changed, err := e.JoyLifeCivilMountCommand(world, actor, roles, "getMajorUser", gameconfig.Row{"activityId": int64(817), "campId": p.SectID})
	if err != nil {
		return nil, nil, err
	}
	w, err := e.joyCivilMountWorld(world, Get(actor, 1061), 817)
	if err != nil {
		return nil, nil, err
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	rows := []JoyLifePowerRow{}
	for id, m := range w.Members {
		if m.Sect != p.SectID || m.Rank < 1 {
			continue
		}
		r := roles[m.Account]
		if r == nil || r.ID != id || Get(r, 1061) != Get(actor, 1061) {
			return nil, nil, Deny("civilization rank member unavailable")
		}
		v, er := e.joyCivilState(r, 817, false)
		if er != nil {
			return nil, nil, er
		}
		if v == nil || v.Period != w.Period || v.SectID != p.SectID {
			return nil, nil, Deny("civilization rank state unavailable")
		}
		_, power := e.joyCivilProperty(v)
		row := JoyLifePowerRow{PlayerID: id, Rank: m.Rank, Value: strconv.FormatInt(power, 10), Param: strconv.FormatInt(v.StateID, 10)}
		if id == actor.ID {
			out.RankMsg.MyRank = m.Rank
			out.RankMsg.MyValue = row.Value
			b, er := json.Marshal(row)
			if er != nil {
				return nil, nil, er
			}
			out.RankMsg.MyRankMsg = string(b)
		}
		if m.Rank <= 100 {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Rank < rows[j].Rank })
	b, err := json.Marshal(map[string]any{"rankTemp": rows, "rankInfo": rows})
	if err != nil {
		return nil, nil, err
	}
	out.RankMsg.RankList = string(b)
	return out, changed, nil
}
