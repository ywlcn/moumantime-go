package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampNPCUnit struct {
	Index int64 `json:"index" msgpack:"index"`
	Num   int64 `json:"num" msgpack:"num"`
	MaxHP int64 `json:"maxHp" msgpack:"maxHp"`
}
type SixCampTileState struct {
	Tile, Camp, WallHP, InitializedAt int64
	NPCs                              []SixCampNPCUnit
}
type SixCampTilesState struct{ Rows map[int64]*SixCampTileState }

func (e *Engine) sixCampCanonicalTile(id int64) (int64, error) {
	row := e.Config.Get("SixCampTile", id)
	if row == nil || row.N("mapType") != 1 {
		return 0, Deny("unknown six camp tile")
	}
	city := row.N("city")
	if city == 0 {
		return id, nil
	}
	for _, r := range e.Config.Tables["SixCampTile"] {
		if r.N("mapType") == 1 && r.N("city") == city && r.N("tid") < id {
			id = r.N("tid")
		}
	}
	return id, nil
}
func (e *Engine) sixCampTileState(shared, actor *storage.Role, id int64) (*SixCampTileState, *SixCampTilesState, string, error) {
	id, err := e.sixCampCanonicalTile(id)
	if err != nil {
		return nil, nil, "", err
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, nil, "", err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil {
		return nil, nil, "", Deny("six camp real group required")
	}
	group := v.Unions[g.ID].Group
	key := fmt.Sprintf("six-camp:tiles:%d:%d", v.Period, group)
	state, err := readPrivate[*SixCampTilesState](shared, key)
	if err != nil {
		return nil, nil, "", err
	}
	if state == nil {
		state = &SixCampTilesState{Rows: map[int64]*SixCampTileState{}}
	}
	if state.Rows == nil {
		state.Rows = map[int64]*SixCampTileState{}
	}
	if state.Rows[id] == nil {
		tile := e.Config.Get("SixCampTile", id)
		camp := int64(0)
		for uid, r := range v.Unions {
			guild := u.Guilds[uid]
			if r.Group == group && guild != nil && len(guild.Members) > 0 && tile.N("city") > 0 && e.Config.Get("SixCampType", r.Camp).N("city") == tile.N("city") {
				camp = r.Camp
				break
			}
		}
		row := &SixCampTileState{Tile: id, Camp: camp, WallHP: 100, InitializedAt: e.Sec(), NPCs: []SixCampNPCUnit{}}
		// Local initial garrison: one team per actual configured NPC entry, one
		// normalized soldier per team, matching basePower=1 and defenderRate=1000.
		for index, npc := range tile.A("npc_mod") {
			if e.Config.Get("SixCampNpc", gameconfig.Number(npc)) == nil {
				return nil, nil, "", Deny("six camp NPC config missing")
			}
			row.NPCs = append(row.NPCs, SixCampNPCUnit{Index: int64(index), Num: 1, MaxHP: 1})
		}
		state.Rows[id] = row
	}
	return state.Rows[id], state, key, nil
}
func (e *Engine) SixCampTileQuery(shared, actor *storage.Role, players []*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	if guild == nil || v.EnteredUnion[actor.ID] != guild.ID || v.Entered[actor.ID] != v.Unions[guild.ID].Group {
		return nil, Deny("six camp current map entry required")
	}
	ids := args.A("tileList")
	if op != "tileTeamCount" {
		ids = []any{args.N("tileTid")}
	}
	if len(ids) == 0 || len(ids) > 500 {
		return nil, Deny("invalid six camp tile list")
	}
	counts := []any{}
	var result any
	for _, player := range append([]*storage.Role{actor}, players...) {
		g := u.ForRole(player.ID)
		if g == nil || v.Unions[g.ID] == nil || v.Unions[g.ID].Group != v.Unions[guild.ID].Group || v.EnteredUnion[player.ID] != g.ID {
			continue
		}
		if err = e.SixCampMarchSync(shared, player); err != nil {
			return nil, err
		}
	}
	for _, raw := range ids {
		tile, state, key, er := e.sixCampTileState(shared, actor, gameconfig.Number(raw))
		if er != nil {
			return nil, er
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
			g := u.ForRole(player.ID)
			if g == nil || v.Unions[g.ID] == nil || v.Unions[g.ID].Group != v.Unions[guild.ID].Group || v.EnteredUnion[player.ID] != g.ID {
				continue
			}
			for _, kind := range e.Config.Tables["SoldierType"] {
				k := kind.N("tid")
				n := Get(player, Key(19147, k))
				if n <= 0 || Get(player, Key(37147, k)) != 0 {
					continue
				}
				at, er := e.sixCampCanonicalTile(Get(player, Key(44147, k)))
				if er != nil || at != tile.Tile {
					continue
				}
				unit := map[string]any{"arriveTime": e.Sec(), "lossInfo": map[string]any{"playerId": player.ID, "soldierType": k, "soldierTid": Get(player, Key(20147, k)), "lossCount": n, "preCount": n, "totalCount": n}}
				if v.Unions[g.ID].Camp == tile.Camp {
					defenders = append(defenders, unit)
					defenderCount += n
				} else {
					attackers = append(attackers, unit)
				}
			}
		}
		sort.Slice(defenders, func(i, j int) bool {
			return gameconfig.Row(defenders[i].(map[string]any)["lossInfo"].(map[string]any)).N("playerId") < gameconfig.Row(defenders[j].(map[string]any)["lossInfo"].(map[string]any)).N("playerId")
		})
		counts = append(counts, map[string]any{"tileTid": tile.Tile, "atkCount": len(attackers), "defCount": int64(len(defenders)) + npcTeams})
		result = map[string]any{"tileTid": tile.Tile, "camp": tile.Camp, "wallHp": tile.WallHP, "defenderCount": defenderCount, "occupierPlayerId": int64(-1), "occupierCity": int64(0), "buffTid": int64(0), "attackerList": attackers, "defenderList": defenders, "npcList": tile.NPCs, "laseNpcRecoverTime": tile.InitializedAt, "inFight": false}
		if err = writePrivate(shared, key, state); err != nil {
			return nil, err
		}
	}
	if err = writePrivate(shared, "six-camp:world", v); err != nil {
		return nil, err
	}
	if op == "tileTeamCount" {
		return map[string]any{"countList": counts}, nil
	}
	if op != "getTileInfo" && op != "getTileDetail" {
		return nil, Deny("unsupported six camp tile query")
	}
	return result, nil
}

func (e *Engine) SixCampTileAccounts(shared *storage.Role, roleID int64) ([]string, error) {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(roleID)
	if g == nil || v.Unions[g.ID] == nil {
		return nil, Deny("six camp real group required")
	}
	group := v.Unions[g.ID].Group
	accounts := []string{}
	for id, other := range u.Guilds {
		if v.Unions[id] == nil || v.Unions[id].Group != group {
			continue
		}
		for _, member := range other.Members {
			if member.Account != "" {
				accounts = append(accounts, member.Account)
			}
		}
	}
	sort.Strings(accounts)
	return accounts, nil
}
