package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Local compatibility configuration; original live donate tables are absent.
// The same rows are exposed for client configuration/consumer verification.
func UnionAreaWarDonateConfigs() []any {
	return []any{
		map[string]any{"id": 1, "type": 1, "param": 0, "high": 0, "exp": 10, "consume": "101000=10|101000=20|101000=30", "ageNum": "0", "rewards": "101000=1,1"},
		map[string]any{"id": 2, "type": 2, "param": 0, "high": 1, "exp": 20, "consume": "101000=50", "ageNum": "0", "rewards": "101000=2,1"},
		map[string]any{"id": 3, "type": 1, "param": 1, "high": 0, "exp": 5, "consume": "101000=5|101000=10|101000=15", "ageNum": "101=3|201=5", "rewards": ""},
	}
}

type UnionAreaWarBuildParam struct{ ID, Count, PropCount, Age int64 }
type unionAreaWarDonate struct {
	Day    int64
	Counts map[int64]int64
	Value  int64
}
type UnionAreaWarDonateInfo struct {
	ID    int64 `json:"id" msgpack:"id"`
	Count int64 `json:"count" msgpack:"count"`
}

func (e *Engine) unionAreaWarDonateState(actor *storage.Role, period, union int64) (*unionAreaWarDonate, error) {
	key := fmt.Sprintf("union-area-war:donate:%d:%d:%d", period, Get(actor, 1061), union)
	v, err := readPrivate[*unionAreaWarDonate](actor, key)
	if err != nil {
		return nil, err
	}
	if v == nil {
		v = &unionAreaWarDonate{}
	}
	day := (e.Sec() + 28800) / 86400
	if v.Day != day {
		v.Day = day
		v.Counts = nil
	}
	if v.Counts == nil {
		v.Counts = map[int64]int64{}
	}
	return v, nil
}
func (e *Engine) unionAreaWarDonateInfo(actor *storage.Role, period, union int64) ([]UnionAreaWarDonateInfo, error) {
	v, err := e.unionAreaWarDonateState(actor, period, union)
	if err != nil {
		return nil, err
	}
	out := []UnionAreaWarDonateInfo{}
	for id := int64(1); id <= 3; id++ {
		if v.Counts[id] > 0 {
			out = append(out, UnionAreaWarDonateInfo{id, v.Counts[id]})
		}
	}
	return out, nil
}
func (e *Engine) UnionAreaWarBuild(shared, actor *storage.Role, players map[string]*storage.Role, activity int64, params []UnionAreaWarBuildParam) (any, error) {
	if activity != 820 || len(params) < 1 || len(params) > 5 {
		return nil, Deny("invalid territory construction")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := unions.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("territory union required")
	}
	if _, err = e.UnionAreaWarCities(shared, actor, players, "stronghold_detail", gameconfig.Row{"activityId": activity, "unionId": g.ID}); err != nil {
		return nil, err
	}
	p, end, _ := e.activityPeriod()
	if e.Sec() < p+86400 || e.Sec() >= end {
		return nil, Deny("territory construction closed")
	}
	key := fmt.Sprintf("union-area-war:city:%d:%d", Get(actor, 1061), g.ID)
	city, err := readPrivate[*UnionAreaWarCity](shared, key)
	if err != nil {
		return nil, err
	}
	if !e.unionAreaWarBuildStageAllowed(city) {
		return nil, Deny("territory round construction unavailable")
	}
	state, err := e.unionAreaWarDonateState(actor, p, g.ID)
	if err != nil {
		return nil, err
	}
	age := e.Config.Get("Leader", Get(actor, 5001)).N("leader_age")
	if age <= 0 {
		return nil, Deny("territory leader age unavailable")
	}
	responds := []any{}
	totalAward := NewAward()
	for _, q := range params {
		if q.ID != params[0].ID || q.ID < 1 || q.ID > 3 || q.Age != age || q.Count < 1 || q.Count > 1000 {
			return nil, Deny("invalid territory construction parameter")
		}
		old := state.Counts[q.ID]
		count, cost, exp, reward := int64(1), int64(0), int64(10), int64(1)
		switch q.ID {
		case 1:
			if len(params) != 1 || old >= 3 || q.Count != old+1 {
				return nil, Deny("territory daily construction limit or stale count")
			}
			cost = q.Count * 10
		case 2:
			if len(params) != 1 || q.Count != 1 {
				return nil, Deny("territory advanced batch unavailable")
			}
			count = q.Count
			cost = count * 50
			exp = 20
			reward = 2
		case 3:
			limit := int64(3)
			if age >= 201 {
				limit = 5
			}
			if old >= limit || q.Count != old+1 {
				return nil, Deny("territory donation age limit or stale count")
			}
			cost = min(q.Count, int64(3)) * 5
			exp = 5
			reward = 0
		}
		if q.PropCount != cost {
			return nil, Deny("territory construction cost mismatch")
		}
		if city.Exp > 9007199254740991-exp*count || city.GoodNum > 9007199254740991-exp*count || state.Value > 9007199254740991-exp*count || old > 9007199254740991-count {
			return nil, Deny("territory construction overflow")
		}
		if err = Spend(actor, 101000, cost); err != nil {
			return nil, err
		}
		award := NewAward()
		if reward > 0 {
			if err = e.Grant(actor, totalAward, 101000, reward*count); err != nil {
				return nil, err
			}
		}
		state.Counts[q.ID] += count
		if q.ID == 3 {
			city.GoodNum += exp * count
			state.Value += exp * count
		} else {
			city.Exp += exp * count
			city.Level = min(int64(5), 1+city.Exp/100)
		}
		// Construction changes future strength only: it never heals current defenders.
		for unit := int64(1); unit <= count; unit++ {
			responds = append(responds, map[string]any{"areaInfo": map[string]any{"lv": city.Level, "lockLv": city.LockLevel, "exp": city.Exp, "hp": city.HP, "curHp": city.CurHP, "lockDonateRank": city.LockDonateRank}, "donateInfo": UnionAreaWarDonateInfo{q.ID, old + unit}, "awardData": award})
		}
	}
	// The original model reads the first matching id, while panels iterate all rows.
	// Every repeated response therefore carries the final committed counter.
	for _, raw := range responds {
		row := raw.(map[string]any)
		info := row["donateInfo"].(UnionAreaWarDonateInfo)
		info.Count = state.Counts[info.ID]
		row["donateInfo"] = info
	}
	responds[0].(map[string]any)["awardData"] = totalAward
	if err = writePrivate(actor, fmt.Sprintf("union-area-war:donate:%d:%d:%d", p, Get(actor, 1061), g.ID), state); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, key, city); err != nil {
		return nil, err
	}
	return map[string]any{"responds": responds}, nil
}
func (e *Engine) UnionAreaWarDonateRank(shared, actor *storage.Role, players map[string]*storage.Role, kind, partition int64) (any, error) {
	if kind != 5 || partition != 0 {
		return nil, Deny("unsupported territory rank")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := unions.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("territory union required")
	}
	if _, err = e.UnionAreaWarCities(shared, actor, players, "stronghold_detail", gameconfig.Row{"activityId": 820, "unionId": g.ID}); err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	world, err := e.unionAreaWarWorld(shared, players, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	rows := []ActivityRankListRow{}
	for _, entry := range world.Entries {
		if entry.Union != g.ID {
			continue
		}
		for id, account := range entry.Members {
			m, ok := g.Members[id]
			if !ok || m.Account != account || m.Joined > p+86400 {
				continue
			}
			r := players[account]
			if r == nil || r.ID != id {
				return nil, ErrUnionParticipants
			}
			if Get(r, 1061) != Get(actor, 1061) || Get(r, Key(2004, 1022)) == 0 {
				continue
			}
			v, er := e.unionAreaWarDonateState(r, p, g.ID)
			if er != nil {
				return nil, er
			}
			rows = append(rows, ActivityRankListRow{PlayerID: id, Value: strconv.FormatInt(v.Value, 10)})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, _ := strconv.ParseInt(rows[i].Value, 10, 64)
		b, _ := strconv.ParseInt(rows[j].Value, 10, 64)
		if a == b {
			return rows[i].PlayerID < rows[j].PlayerID
		}
		return a > b
	})
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	for i := range rows {
		rows[i].Rank = int64(i + 1)
		if rows[i].PlayerID == actor.ID {
			out.RankMsg.MyRank = rows[i].Rank
			out.RankMsg.MyValue = rows[i].Value
			raw, _ := json.Marshal(rows[i])
			out.RankMsg.MyRankMsg = string(raw)
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": rows})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(raw)
	return out, nil
}
