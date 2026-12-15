package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// The common rank view uses partition147; the native settlement promotion
// preview requests the same union standings with partition0.
// Local ranks use actual current-group merit; hunting merit remains excluded.
func (e *Engine) SixCampActivityRankList(shared, actor *storage.Role, players map[string]*storage.Role, kind, partition int64) (*ActivityRankListResult, error) {
	if Get(actor, Key(2004, 1034)) == 0 || (kind != 1 && kind != 2) || (partition != 147 && !(kind == 2 && partition == 0)) {
		return nil, Deny("six camp rank unavailable")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if own == nil || v.Unions[own.ID] == nil {
		return sixCampEmptyRankList(), nil
	}
	group := v.Unions[own.ID].Group
	type row struct {
		id, score int64
		data      map[string]any
	}
	rows := []row{}
	mine := actor.ID
	if kind == 2 {
		mine = own.ID
	}
	myScore := int64(0)
	for uid, g := range u.Guilds {
		if v.Unions[uid] == nil || v.Unions[uid].Group != group || len(g.Members) == 0 {
			continue
		}
		total := int64(0)
		power := int64(0)
		for pid, member := range g.Members {
			r := players[member.Account]
			if r == nil || r.ID != pid {
				return nil, ErrUnionParticipants
			}
			score := int64(0)
			if v.EnteredUnion[pid] == uid && Get(r, Key(2004, 1034)) != 0 {
				ledger, er := e.sixCampScoreLedger(r)
				if er != nil {
					return nil, er
				}
				score = ledger.Score
			}
			if score < 0 || score > 9007199254740991-total {
				return nil, Deny("six camp rank score overflow")
			}
			total += score
			for _, k := range e.Config.Tables["SoldierType"] {
				power += max(int64(0), Get(r, Key(55099, k.N("tid"))))
			}
			if kind == 1 && v.EnteredUnion[pid] == uid && Get(r, Key(2004, 1034)) != 0 {
				rows = append(rows, row{pid, score, map[string]any{"playerId": pid, "value": strconv.FormatInt(score, 10)}})
			}
		}
		if kind == 2 {
			leader := players[g.Members[g.Leader].Account]
			if leader == nil || leader.ID != g.Leader {
				return nil, ErrUnionParticipants
			}
			counts := map[int64]int64{}
			if m := metadata[uid]; m != nil {
				for _, t := range m.Trophies {
					counts[t.TrophyTid]++
				}
			}
			tids := []int64{}
			for tid := range counts {
				tids = append(tids, tid)
			}
			sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
			trophies := []any{}
			for _, tid := range tids {
				trophies = append(trophies, map[string]any{"tid": tid, "count": counts[tid]})
			}
			name, _ := leader.Attributes["7001"].(string)
			rows = append(rows, row{uid, total, map[string]any{"baseData": map[string]any{"unionId": uid, "name": g.Name, "serverId": Get(leader, 1061), "flag": g.Flag, "trophies": trophies, "medalType": []any{}}, "masterId": g.Leader, "masterName": name, "fightValue": power, "score": total, "value": strconv.FormatInt(total, 10)}})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score == rows[j].score {
			return rows[i].id < rows[j].id
		}
		return rows[i].score > rows[j].score
	})
	// Freeze the actual group standings once settlement starts. Queries and
	// reward claims read the same snapshot, including after process restart.
	if e.Sec() >= v.Period+144*3600 {
		key := fmt.Sprintf("six-camp:rank-final:%d:%d", group, kind)
		final, er := readPrivate[*SixCampFrozenRank](shared, key)
		if er != nil {
			return nil, er
		}
		if final == nil || final.Period != v.Period {
			final = &SixCampFrozenRank{Period: v.Period, Rows: []SixCampPeakRankRow{}}
			for _, r := range rows {
				final.Rows = append(final.Rows, SixCampPeakRankRow{ID: r.id, Score: r.score, Data: r.data})
			}
			if er = writePrivate(shared, key, final); er != nil {
				return nil, er
			}
		}
		rows = nil
		for _, r := range final.Rows {
			rows = append(rows, row{r.ID, r.Score, r.Data})
		}
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, r := range rows {
		r.data["rank"] = int64(i + 1)
		if r.id == mine {
			myScore = r.score
			out.RankMsg.MyRank = int64(i + 1)
			raw, er := json.Marshal(r.data)
			if er != nil {
				return nil, er
			}
			out.RankMsg.MyRankMsg = string(raw)
		}
		if i < 100 {
			list = append(list, r.data)
		}
	}
	out.RankMsg.MyValue = strconv.FormatInt(myScore, 10)
	raw, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(raw)
	return out, nil
}
