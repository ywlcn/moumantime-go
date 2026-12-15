package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const LycheeHistoryKey = "lychee:history"

type LycheePlunder struct {
	Gain int64 `json:"gain"`
	Loss int64 `json:"loss"`
}
type LycheeFightLog struct {
	PlayerID        int64  `json:"playerId" msgpack:"playerId"`
	UnionID         int64  `json:"unionId" msgpack:"unionId"`
	TargetUnionID   int64  `json:"targetUnionId" msgpack:"targetUnionId"`
	UnionName       string `json:"unionName" msgpack:"unionName"`
	TargetUnionName string `json:"targetUnionName" msgpack:"targetUnionName"`
	KillCnt         int64  `json:"killCnt" msgpack:"killCnt"`
	AddCnt          int64  `json:"addCnt" msgpack:"addCnt"`
	DecCnt          int64  `json:"decCnt" msgpack:"decCnt"`
	Time            int64  `json:"time" msgpack:"time"`
}
type LycheeHistoryRound struct {
	Start  int64                                        `json:"start"`
	Totals map[int64]map[int64]map[int64]*LycheePlunder `json:"totals"`
	Attack map[int64][]LycheeFightLog                   `json:"attack"`
	Defend map[int64][]LycheeFightLog                   `json:"defend"`
}
type LycheeHistoryWorld struct {
	Servers map[int64]*LycheeHistoryRound `json:"servers"`
}

func ReadLycheeHistory(world *storage.Role) (*LycheeHistoryWorld, error) {
	v, err := readPrivate[*LycheeHistoryWorld](world, LycheeHistoryKey)
	if v == nil {
		v = &LycheeHistoryWorld{}
	}
	if v.Servers == nil {
		v.Servers = map[int64]*LycheeHistoryRound{}
	}
	return v, err
}

// Record only committed combat facts; earlier versions' missing per-opponent
// history is not inferred from aggregate scores or invented for display.
func (e *Engine) lycheeRecordFight(world, unions, actor *storage.Role, start, from, to int64, result map[string]any) error {
	ledger, err := ReadLycheeHistory(world)
	if err != nil {
		return err
	}
	server := Get(actor, 1061)
	rr := ledger.Servers[server]
	if rr == nil || rr.Start != start {
		rr = &LycheeHistoryRound{Start: start}
		ledger.Servers[server] = rr
	}
	if rr.Totals == nil {
		rr.Totals = map[int64]map[int64]map[int64]*LycheePlunder{}
	}
	if rr.Attack == nil {
		rr.Attack = map[int64][]LycheeFightLog{}
	}
	if rr.Defend == nil {
		rr.Defend = map[int64][]LycheeFightLog{}
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return err
	}
	a, b := registry.Guilds[from], registry.Guilds[to]
	if a == nil || b == nil {
		return Deny("lychee history unions unavailable")
	}
	if rr.Totals[from] == nil {
		rr.Totals[from] = map[int64]map[int64]*LycheePlunder{}
	}
	if rr.Totals[from][to] == nil {
		rr.Totals[from][to] = map[int64]*LycheePlunder{}
	}
	total := rr.Totals[from][to][actor.ID]
	if total == nil {
		total = &LycheePlunder{}
		rr.Totals[from][to][actor.ID] = total
	}
	gain, loss := result["addCnt"].(int64), result["decCnt"].(int64)
	total.Gain += gain
	total.Loss += loss
	kill := int64(0)
	if result["win"].(bool) {
		kill = 1
	}
	entry := LycheeFightLog{PlayerID: actor.ID, UnionID: from, TargetUnionID: to, UnionName: a.Name, TargetUnionName: b.Name, KillCnt: kill, AddCnt: gain, DecCnt: loss, Time: e.Sec() * 1000}
	limit := e.Config.Constants.N("LYCHEE_LOG_MAX_COUNT")
	if limit < 1 || limit > 1000 {
		return Deny("lychee log limit missing")
	}
	appendLog := func(list []LycheeFightLog) []LycheeFightLog {
		list = append(list, entry)
		if int64(len(list)) > limit {
			list = append([]LycheeFightLog(nil), list[len(list)-int(limit):]...)
		}
		return list
	}
	rr.Attack[from] = appendLog(rr.Attack[from])
	rr.Defend[to] = appendLog(rr.Defend[to])
	return writePrivate(world, LycheeHistoryKey, ledger)
}
func (e *Engine) LycheeHistory(world, unions, actor *storage.Role, actual []*storage.Role, op string, unionID, typ int64) (any, error) {
	base, err := e.LycheeBaseData(world, unions, actor, actual)
	if err != nil {
		return nil, err
	}
	if !base.HasQualification {
		return nil, Deny("lychee participation unavailable")
	}
	seasons, err := ReadLycheeWorld(world)
	if err != nil {
		return nil, err
	}
	season := seasons.Servers[Get(actor, 1061)]
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	en := season.Entrants[unionID]
	if en == nil || en.GroupIndex != base.GroupIndex || registry.Guilds[unionID] == nil {
		return nil, Deny("lychee history union unavailable")
	}
	ledger, err := ReadLycheeHistory(world)
	if err != nil {
		return nil, err
	}
	rr := ledger.Servers[Get(actor, 1061)]
	start := base.StageTimeList[base.Round-1] / 1000
	if rr == nil || rr.Start != start {
		rr = &LycheeHistoryRound{Start: start}
	}
	if op == "getLogList" {
		if unionID != base.UnionID || typ < 1 || typ > 2 {
			return nil, Deny("lychee own union log required")
		}
		list := []LycheeFightLog{}
		if typ == 1 {
			list = append(list, rr.Attack[unionID]...)
		} else {
			list = append(list, rr.Defend[unionID]...)
		}
		return map[string]any{"logsList": list}, nil
	}
	if op != "getUnionAttackInfo" && op != "getUnionDefendInfo" {
		return nil, Deny("unknown lychee history query")
	}
	groups := map[int64]map[int64]*LycheePlunder{}
	if op == "getUnionAttackInfo" {
		groups = rr.Totals[unionID]
	} else {
		for from, targets := range rr.Totals {
			if players := targets[unionID]; players != nil {
				groups[from] = players
			}
		}
	}
	type detail struct {
		id, total int64
		list      []any
	}
	details := []detail{}
	for id, players := range groups {
		ids := []int64{}
		for player := range players {
			ids = append(ids, player)
		}
		value := func(id int64) int64 {
			if op == "getUnionAttackInfo" {
				return players[id].Gain
			}
			return players[id].Loss
		}
		sort.Slice(ids, func(i, j int) bool {
			if value(ids[i]) == value(ids[j]) {
				return ids[i] < ids[j]
			}
			return value(ids[i]) > value(ids[j])
		})
		row := detail{id: id, list: []any{}}
		for _, player := range ids {
			n := value(player)
			row.total += n
			row.list = append(row.list, map[string]any{"playerId": player, "lycheeCnt": n})
		}
		details = append(details, row)
	}
	sort.Slice(details, func(i, j int) bool {
		if details[i].total == details[j].total {
			return details[i].id < details[j].id
		}
		return details[i].total > details[j].total
	})
	list := []any{}
	for _, d := range details {
		list = append(list, map[string]any{"unionId": d.id, "playerAttackInfoList": d.list})
	}
	return map[string]any{"infoList": list}, nil
}
