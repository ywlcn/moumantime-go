package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

// YanFireRankList is the native JSON-in-msgpack read contract. The existing
// YanFireActivityRank continues to own settlement and never sees display rows.
func (e *Engine) YanFireRankList(world, actor *storage.Role, roles map[string]*storage.Role, kind, camp int64) (*ActivityRankListResult, error) {
	if Get(actor, Key(2004, 5038)) == 0 || actor.ID <= 0 || kind < 1601 || kind > 1605 {
		return nil, Deny("yan fire ranking unavailable")
	}
	if kind == 1602 || kind == 1604 {
		if camp < 1 || camp > 3 {
			return nil, Deny("invalid yan fire camp")
		}
	} else if camp != 0 {
		return nil, Deny("invalid yan fire partition")
	}
	roster, err := e.yanFireWorld(world)
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	b, err := e.yanFireBattle(world, roster.Period)
	if err != nil {
		return nil, err
	}
	// Mirror the authoritative settlement projection; no polling score is added.
	e.yanFireSettle(b)
	e.yanFireCombatTick(b)
	if err = writePrivate(world, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	if err = writePrivate(world, yanFireKey, roster); err != nil {
		return nil, err
	}
	scores := yanFireCombat(b).Scores
	if e.Sec() >= roster.Period+106*3600 {
		settled, er := e.yanFireSettlement(world, roster)
		if er != nil {
			return nil, er
		}
		scores = settled.Scores
	}
	totals := map[int64]int64{}
	groups := map[int64]*YanFireUnion{}
	self := actor.ID
	mine := roster.member(actor)
	if kind == 1602 || kind == 1605 {
		self = 0
		if mine != nil {
			self = mine.ID
		}
	} else if kind == 1603 {
		self = 0
		if mine != nil {
			self = mine.Camp
		}
	}
	for _, g := range roster.Unions {
		if (kind == 1602 || kind == 1604) && g.Camp != camp {
			continue
		}
		groups[g.ID] = g
		for pid, m := range g.Members {
			key := pid
			value := scores[pid]
			if kind == 1602 || kind == 1605 {
				key = g.ID
			} else if kind == 1603 {
				if g.Camp < 1 || g.Camp > 3 {
					continue
				}
				key = g.Camp
			}
			if kind == 1605 {
				r := roles[m.Account]
				if r == nil || r.ID != pid {
					return nil, ErrUnionParticipants
				}
				value = 0
				for _, f := range e.Config.Tables["SoldierType"] {
					n := max(int64(0), Get(r, Key(55099, f.N("tid"))))
					if n > 9007199254740991-value {
						return nil, Deny("yan fire power overflow")
					}
					value += n
				}
			}
			if value < 0 || totals[key] > 9007199254740991-value {
				return nil, Deny("yan fire rank overflow")
			}
			totals[key] += value
		}
	}
	rows := []any{}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyRankMsg: "null", MyValue: fmt.Sprint(totals[self])}}
	for _, v := range yanFireSortedScores(totals) {
		row := map[string]any{"playerId": v.ID, "rank": v.Rank, "value": fmt.Sprint(v.Score)}
		if kind == 1603 {
			row["campId"] = v.ID
		}
		if kind == 1602 || kind == 1605 {
			g := unions.Guilds[v.ID]
			if g == nil {
				continue
			}
			name := ""
			if leader := roles[g.Members[g.Leader].Account]; leader != nil && leader.ID == g.Leader {
				name, _ = leader.Attributes["7001"].(string)
			}
			row["baseData"] = map[string]any{"unionId": g.ID, "name": g.Name, "flag": g.Flag, "serverId": g.ServerID, "trophies": []any{}, "medalType": []any{}}
			row["masterId"], row["masterName"], row["fightValue"], row["unionId"], row["campId"] = g.Leader, name, v.Score, g.ID, groups[g.ID].Camp
		}
		rows = append(rows, row)
		if v.ID == self {
			out.RankMsg.MyRank = v.Rank
			raw, _ := json.Marshal(row)
			out.RankMsg.MyRankMsg = string(raw)
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": rows})
	out.RankMsg.RankList = string(raw)
	return out, err
}
