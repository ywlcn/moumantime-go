package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// JoyLifeCivilPowerRank reads real bounded civilization members, across factions.
func (e *Engine) JoyLifeCivilPowerRank(world, actor *storage.Role, roles map[string]*storage.Role, tid, partition int64) (any, []string, error) {
	return e.joyCivilPowerRank(world, actor, roles, tid, partition, true)
}

func (e *Engine) joyCivilPowerRank(world, actor *storage.Role, roles map[string]*storage.Role, tid, partition int64, refresh bool) (any, []string, error) {
	if tid != 1201 || partition != 0 || !e.JoyLifePublished(actor) || Get(actor, 16180) != 816 {
		return nil, nil, Deny("civilization power rank unavailable")
	}
	start, end, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifeCivilization](actor, joyCivilKey(816))
	if err != nil {
		return nil, nil, err
	}
	if p == nil || p.Period != start || p.Kind != 263 || p.ActivityID != 816 {
		return nil, nil, Deny("current civilization participation required")
	}
	changed := []string{}
	if refresh && e.Sec() < end {
		_, changed, err = e.JoyLifeCivilMountCommand(world, actor, roles, "getMajorUser", gameconfig.Row{"activityId": int64(816), "campId": p.SectID})
		if err != nil {
			return nil, nil, err
		}
	}
	w, err := e.joyCivilMountWorld(world, Get(actor, 1061))
	if err != nil {
		return nil, nil, err
	}
	rows := []JoyLifePowerRow{}
	for id, m := range w.Members {
		r := roles[m.Account]
		if r == nil || r.ID != id || Get(r, 1061) != Get(actor, 1061) {
			return nil, nil, Deny("civilization rank member unavailable")
		}
		v, er := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
		if er != nil {
			return nil, nil, er
		}
		if v == nil || v.Period != start || v.Kind != 263 || v.ActivityID != 816 || e.joyCivilRow("JoylifeState", 263, v.StateID) == nil {
			return nil, nil, Deny("civilization rank state unavailable")
		}
		_, power := e.joyCivilProperty(v)
		if power <= 0 {
			continue
		}
		rows = append(rows, JoyLifePowerRow{PlayerID: id, Value: strconv.FormatInt(power, 10), Param: strconv.FormatInt(v.StateID, 10)})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, _ := strconv.ParseInt(rows[i].Value, 10, 64)
		b, _ := strconv.ParseInt(rows[j].Value, 10, 64)
		if a != b {
			return a > b
		}
		return rows[i].PlayerID < rows[j].PlayerID
	})
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	for i := range rows {
		rows[i].Rank = int64(i + 1)
		if rows[i].PlayerID == actor.ID {
			out.RankMsg.MyRank = rows[i].Rank
			out.RankMsg.MyValue = rows[i].Value
			b, er := json.Marshal(rows[i])
			if er != nil {
				return nil, nil, er
			}
			out.RankMsg.MyRankMsg = string(b)
		}
	}
	if len(rows) > 100 {
		rows = rows[:100]
	}
	b, err := json.Marshal(map[string]any{"rankTemp": rows, "rankInfo": rows})
	if err != nil {
		return nil, nil, err
	}
	out.RankMsg.RankList = string(b)
	return out, changed, nil
}
