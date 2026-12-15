package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) sixCampPeakCanonicalTile(id int64) (int64, error) {
	row := e.Config.Get("SixCampTile", id)
	if row == nil || row.N("mapType") != 2 {
		return 0, Deny("unknown peak tile")
	}
	if row.N("city") != 0 {
		for _, r := range e.Config.Tables["SixCampTile"] {
			if r.N("mapType") == 2 && r.N("city") == row.N("city") && r.N("tid") < id {
				id = r.N("tid")
			}
		}
	}
	return id, nil
}

// Lock only players actually entered into this independent period, not whole guilds.
func (e *Engine) SixCampPeakTileAccounts(shared *storage.Role) ([]string, error) {
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, entry := range v.Entered {
		if entry.Account != "" {
			set[entry.Account] = true
		}
	}
	out := []string{}
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) SixCampPeakTileQuery(shared, actor *storage.Role, players []*storage.Role, op string, args gameconfig.Row) (any, error) {
	if op != "getTileInfo" && op != "getTileDetail" && op != "tileTeamCount" {
		return nil, Deny("unknown peak tile query")
	}
	if _, err := e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": args.N("activityId"), "floorId": int64(10000), "groupId": e.GroupID()}); err != nil {
		return nil, err
	}
	for _, player := range players {
		if err := e.SixCampPeakMarchSync(shared, player); err != nil {
			return nil, err
		}
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	ids := args.A("tileList")
	if op != "tileTeamCount" {
		ids = []any{args.N("tileTid")}
	}
	if len(ids) == 0 || len(ids) > 500 {
		return nil, Deny("invalid peak tiles")
	}
	counts := []any{}
	var result any
	for _, raw := range ids {
		id, er := e.sixCampPeakCanonicalTile(gameconfig.Number(raw))
		if er != nil {
			return nil, er
		}
		tile := v.Tiles[id]
		if tile == nil {
			tile = &SixCampTileState{Tile: id, Camp: own.TileCamps[id], WallHP: 100, InitializedAt: e.Sec(), NPCs: []SixCampNPCUnit{}}
			for index, npc := range e.Config.Get("SixCampTile", id).A("npc_mod") {
				if e.Config.Get("SixCampNpc", gameconfig.Number(npc)) == nil {
					return nil, Deny("peak NPC config missing")
				}
				tile.NPCs = append(tile.NPCs, SixCampNPCUnit{Index: int64(index), Num: 1, MaxHP: 1})
			}
			v.Tiles[id] = tile
		}
		attackers, defenders := []any{}, []any{}
		var defenderCount, npcTeams int64
		for _, n := range tile.NPCs {
			defenderCount += n.Num * n.MaxHP
			npcTeams += n.Num
		}
		seen := map[int64]bool{}
		for _, player := range append([]*storage.Role{actor}, players...) {
			if seen[player.ID] {
				continue
			}
			seen[player.ID] = true
			entry, ok := v.Entered[player.ID]
			g := u.ForRole(player.ID)
			if !ok || entry.Account != player.Account || g == nil || g.ID != entry.Union {
				continue
			}
			m, er := e.sixCampPeakMilitary(player)
			if er != nil {
				return nil, er
			}
			if m.Union != g.ID || m.Period != v.Period {
				continue
			}
			for k, troop := range m.Troops {
				if troop.Count <= 0 || troop.Moving {
					continue
				}
				at, er := e.sixCampPeakCanonicalTile(troop.Home)
				if er != nil || at != id {
					continue
				}
				unit := map[string]any{"arriveTime": troop.ArrivedAt, "lossInfo": map[string]any{"playerId": player.ID, "soldierType": k, "soldierTid": troop.Tid, "lossCount": troop.Count, "preCount": troop.Count, "totalCount": troop.Count}}
				if m.Camp == tile.Camp {
					defenders = append(defenders, unit)
					defenderCount += troop.Count
				} else {
					attackers = append(attackers, unit)
				}
			}
		}
		order := func(rows []any) {
			sort.Slice(rows, func(i, j int) bool {
				a := gameconfig.Row(rows[i].(map[string]any)["lossInfo"].(map[string]any))
				b := gameconfig.Row(rows[j].(map[string]any)["lossInfo"].(map[string]any))
				if a.N("playerId") != b.N("playerId") {
					return a.N("playerId") < b.N("playerId")
				}
				return a.N("soldierType") < b.N("soldierType")
			})
		}
		order(attackers)
		order(defenders)
		counts = append(counts, map[string]any{"tileTid": id, "atkCount": len(attackers), "defCount": int64(len(defenders)) + npcTeams})
		result = map[string]any{"tileTid": id, "camp": tile.Camp, "wallHp": tile.WallHP, "defenderCount": defenderCount, "occupierPlayerId": int64(-1), "occupierCity": int64(0), "buffTid": int64(0), "attackerList": attackers, "defenderList": defenders, "npcList": tile.NPCs, "laseNpcRecoverTime": tile.InitializedAt, "inFight": false}
	}
	if err = writePrivate(shared, "six-camp-peak:map", v); err != nil {
		return nil, err
	}
	if op == "tileTeamCount" {
		return map[string]any{"countList": counts}, nil
	}
	return result, nil
}
