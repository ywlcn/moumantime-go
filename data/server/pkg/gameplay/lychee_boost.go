package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const LycheeBoostKey = "lychee:boosts"

type LycheeSpeedBuff struct {
	Type     int64 `json:"type" msgpack:"type"`
	StartMs  int64 `json:"startMs" msgpack:"startMs"`
	EndMs    int64 `json:"endMs" msgpack:"endMs"`
	Value    int64 `json:"value" msgpack:"value"`
	ItemID   int64 `json:"itemId" msgpack:"itemId"`
	PlayerID int64 `json:"playerId" msgpack:"playerId"`
}
type LycheeBoostRound struct {
	Start  int64                       `json:"start"`
	Buffs  map[int64][]LycheeSpeedBuff `json:"buffs"`
	Counts map[int64]map[int64]int64   `json:"counts"`
}
type LycheeBoostWorld struct {
	Servers map[int64]*LycheeBoostRound `json:"servers"`
}

func ReadLycheeBoosts(r *storage.Role) (*LycheeBoostWorld, error) {
	v, err := readPrivate[*LycheeBoostWorld](r, LycheeBoostKey)
	if v == nil {
		v = &LycheeBoostWorld{}
	}
	if v.Servers == nil {
		v.Servers = map[int64]*LycheeBoostRound{}
	}
	return v, err
}
func (e *Engine) LycheeBoostedRaceLine(shared *storage.Role, server, union, line, exp, start, now int64) (map[string]any, error) {
	v, err := ReadLycheeBoosts(shared)
	if err != nil {
		return nil, err
	}
	buffs := []LycheeSpeedBuff{}
	if rr := v.Servers[server]; rr != nil && rr.Start == start-e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME") {
		buffs = rr.Buffs[union]
	}
	return e.lycheeRaceWithBoosts(line, exp, start, now, buffs)
}
func (e *Engine) LycheeBoostBackendConfigs() []any {
	return []any{map[string]any{"key": "CL_LYCHEE_WHIP_REWARD", "value": "170002:101000=1,1000&170003:101000=1,1000&170004:101000=1,1000&170005:101000=1,1000"}, map[string]any{"key": "CL_LYCHEE_SLOW_REWARD", "value": "101000=1,1000"}}
}

// Local operation reward is one diamond per real consumed boost/slow item.
// Each batch extends the configured duration count times; separate actions stack.
func (e *Engine) LycheeBoost(shared, unions, actor *storage.Role, actual []*storage.Role, op string, args gameconfig.Row) (any, *LycheeSpeedBuff, int64, error) {
	if _, err := e.LycheeRoom(shared, unions, actor, actual, "donateBaseData", gameconfig.Row{}); err != nil {
		return nil, nil, 0, err
	}
	base, err := e.LycheeBaseData(shared, unions, actor, actual)
	if err != nil {
		return nil, nil, 0, err
	}
	start := base.StageTimeList[base.Round-1] / 1000
	server := Get(actor, 1061)
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, nil, 0, err
	}
	seasonWorld, err := ReadLycheeWorld(shared)
	if err != nil {
		return nil, nil, 0, err
	}
	season := seasonWorld.Servers[server]
	ledger, err := ReadLycheeBoosts(shared)
	if err != nil {
		return nil, nil, 0, err
	}
	rr := ledger.Servers[server]
	if rr == nil || rr.Start != start {
		rr = &LycheeBoostRound{Start: start, Buffs: map[int64][]LycheeSpeedBuff{}, Counts: map[int64]map[int64]int64{}}
		ledger.Servers[server] = rr
	}
	if rr.Buffs == nil {
		rr.Buffs = map[int64][]LycheeSpeedBuff{}
	}
	if rr.Counts == nil {
		rr.Counts = map[int64]map[int64]int64{}
	}
	if op == "getPlayerSpeedInfo" {
		target := args.N("playerId")
		guild := registry.ForRole(target)
		if guild == nil {
			return nil, nil, 0, Deny("lychee player unavailable")
		}
		en := season.Entrants[guild.ID]
		member := guild.Members[target]
		if en == nil || en.GroupIndex != base.GroupIndex || en.Members[target] == 0 || en.Members[target] != member.Joined || member.Joined > season.StartSec+e.Config.Constants.N("LYCHEE_SIGNUP_TIME") {
			return nil, nil, 0, Deny("lychee player not in group")
		}
		items := []int64{}
		for id := range rr.Counts[target] {
			items = append(items, id)
		}
		sort.Slice(items, func(i, j int) bool { return items[i] < items[j] })
		list := []any{}
		for _, id := range items {
			list = append(list, map[string]any{"itemId": id, "cnt": rr.Counts[target][id]})
		}
		return map[string]any{"speedUpItemList": list}, nil, 0, nil
	}
	if e.Sec() < start+e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME") || e.Sec() >= start+e.Config.Constants.N("LYCHEE_FIGHT_TIME") {
		return nil, nil, 0, Deny("lychee race not active")
	}
	item, count := args.N("itemId"), args.N("cnt")
	if count < 1 || count > 1000 {
		return nil, nil, 0, Deny("invalid lychee boost count")
	}
	target := base.UnionID
	kind := int64(1)
	value, duration := int64(0), int64(0)
	if op == "speedUp" {
		for i, id := range e.Config.Constants.A("LYCHEE_SEPEED_UP_ITEM_LIST") {
			if gameconfig.Number(id) == item {
				ratios, times := e.Config.Constants.A("LYCHEE_SPEED_UP_RATIO_LIST"), e.Config.Constants.A("LYCHEE_SPEED_UP_TIME_LIST")
				if i < len(ratios) && i < len(times) {
					value = gameconfig.Number(ratios[i])
					duration = gameconfig.Number(times[i])
				}
			}
		}
	} else if op == "interfere" {
		kind = 2
		target = args.N("targetUnionId")
		if item != 170001 || target == base.UnionID {
			return nil, nil, 0, Deny("invalid interference target or item")
		}
		value = e.Config.Constants.N("LYCHEE_SLOW_SPEED")
		duration = e.Config.Constants.N("LYCHEE_SLOW_TIME")
	} else {
		return nil, nil, 0, Deny("unsupported lychee boost")
	}
	targetEntry := season.Entrants[target]
	if value <= 0 || duration <= 0 || targetEntry == nil || registry.Guilds[target] == nil || targetEntry.GroupIndex != base.GroupIndex {
		return nil, nil, 0, Deny("lychee boost configuration or target unavailable")
	}
	if len(rr.Buffs[target]) >= 4096 {
		return nil, nil, 0, Deny("lychee boost ledger capacity")
	}
	rooms, err := ReadLycheeRooms(shared)
	if err != nil {
		return nil, nil, 0, err
	}
	car := rooms.Servers[server].Unions[target]
	if car == nil || car.LineID == 0 {
		return nil, nil, 0, Deny("lychee target has no race route")
	}
	line, err := e.LycheeBoostedRaceLine(shared, server, target, car.LineID, car.Exp, start+e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME"), e.Sec())
	if err != nil {
		return nil, nil, 0, err
	}
	if line["endMs"].(int64) > 0 {
		return nil, nil, 0, Deny("lychee target already arrived")
	}
	if err = Spend(actor, item, count); err != nil {
		return nil, nil, 0, err
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, count); err != nil {
		return nil, nil, 0, err
	}
	buff := LycheeSpeedBuff{Type: kind, StartMs: e.Sec() * 1000, EndMs: (e.Sec() + duration*count) * 1000, Value: value, ItemID: item, PlayerID: actor.ID}
	rr.Buffs[target] = append(rr.Buffs[target], buff)
	if kind == 1 {
		if rr.Counts[actor.ID] == nil {
			rr.Counts[actor.ID] = map[int64]int64{}
		}
		rr.Counts[actor.ID][item] += count
	}
	return award, &buff, target, writePrivate(shared, LycheeBoostKey, ledger)
}
