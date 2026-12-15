package gameplay

import (
	"fmt"
	"maps"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Negative storage keys identify additional fleets; UnionID remains the real guild.
func seaFleetByUUID(fleets map[int64]*SeaUnionFleet, unionID int64, uuid string) *SeaUnionFleet {
	for _, f := range fleets {
		if f != nil && f.UnionID == unionID && f.UUID == uuid {
			return f
		}
	}
	return nil
}

// Local v1: one existing summon token creates an original ship-6 fleet. Payment
// issuance and the unverified recharge-reward preview are deliberately separate.
func (e *Engine) SeaGold(shared, unions, actor *storage.Role, op string) (any, error) {
	if Get(actor, Key(2004, 6141)) == 0 || Get(actor, Key(2004, 6143)) == 0 {
		return nil, Deny("gold fleet locked")
	}
	reg, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	g := reg.ForRole(actor.ID)
	if g == nil || g.Members[actor.ID].Account != actor.Account {
		return nil, Deny("gold fleet requires actual union membership")
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, err
	}
	if fleets == nil {
		fleets = map[int64]*SeaUnionFleet{}
	}
	day := (e.Sec() + 8*3600) / 86400
	dayKey, countKey := fmt.Sprintf("sea:gold:day:%d", g.ID), fmt.Sprintf("sea:gold:count:%d", g.ID)
	count := state(shared)[countKey]
	if state(shared)[dayKey] != day {
		count = 0
	}
	if op == "goGoldFleet" {
		if g.Level < e.Config.Constants.N("SEA_TRADE_UNION_LEVEL") || int64(len(g.Members)) < e.Config.Constants.N("SEA_TRADE_UNION_MEM_COUNT") || e.Sec() < g.Members[actor.ID].Joined+e.Config.Constants.N("SEA_TRADE_UNION_JOIN_CD") {
			return nil, Deny("gold fleet union qualification unmet")
		}
		limit := e.Config.Constants.N("SEA_TRADE_UNION_GOLD_DAY_LIMIT")
		if limit <= 0 || count >= limit {
			return nil, Deny("union gold fleet daily limit")
		}
		if Get(actor, Key(13005, 171002)) < 1 {
			return nil, Deny("gold fleet summon token required")
		}
		seq := state(shared)["sea:gold:sequence"] + 1
		if seq <= 0 || seq > 9007199254740991 {
			return nil, Deny("gold fleet sequence exhausted")
		}
		f := &SeaUnionFleet{GoldFleet: true, UUID: fmt.Sprintf("gold-%d-%d", g.ID, seq), UnionID: g.ID, Captain: actor.ID, PrepareTime: e.Sec() * 1000, Donate: map[int64]int64{}, List: []*SeaUnionSlot{}, Power: Get(actor, 8099)}
		if err = e.seaUnionSnapshot(f, actor); err != nil {
			return nil, err
		}
		for slot := int64(1); slot <= 1+e.Config.Constants.N("SEA_TRADE_SUB_SHIP_NUM"); slot++ {
			kind := int64(4)
			if slot == 1 {
				kind = 3
			}
			choices := []gameconfig.Row{}
			for _, row := range e.Config.Tables["SeaTradeShipReward"] {
				if row.N("ship") == 6 && row.N("type") == kind && (row.N("shipSlot") == 0 || row.N("shipSlot") == slot) {
					c := maps.Clone(row)
					if c.N("weight") == 0 {
						c["weight"] = int64(1)
					}
					choices = append(choices, c)
				}
			}
			row, er := weightedSea(choices)
			if er != nil {
				return nil, er
			}
			ship, er := e.seaUnionManifest(actor, slot, row)
			if er != nil {
				return nil, er
			}
			members := []int64{}
			if slot == 1 {
				members = append(members, actor.ID)
			}
			f.List = append(f.List, &SeaUnionSlot{SeaShip: ship, Members: members})
		}
		if err = Spend(actor, 171002, 1); err != nil {
			return nil, err
		}
		fleets[-seq] = f
		state(shared)["sea:gold:sequence"] = seq
		state(shared)[dayKey] = day
		count++
		state(shared)[countKey] = count
	} else if op != "getGoldenShipInfo" {
		return nil, Deny("unsupported gold fleet operation")
	}
	list := []map[string]any{}
	for _, f := range fleets {
		if f == nil || !f.GoldFleet || f.UnionID != g.ID || f.ServerID != Get(actor, 1061) {
			continue
		}
		if err = e.seaUnionDepart(f, g); err != nil {
			if IsRefusal(err) {
				continue
			}
			return nil, err
		}
		if f.EndTime > 0 && f.EndTime <= e.Sec()*1000 && ((f.Shares[actor.ID] == nil || f.Claimed[actor.ID]) && !(f.Captain == actor.ID && f.Pending > 0)) {
			continue
		}
		list = append(list, f.view(actor.ID, e.Sec()*1000))
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["uuid"].(string) < list[j]["uuid"].(string) })
	if err = writePrivate(shared, seaUnionKey, fleets); err != nil {
		return nil, err
	}
	return map[string]any{"goldenShipList": list, "dailyGoldFleetBuyCount": count}, nil
}
