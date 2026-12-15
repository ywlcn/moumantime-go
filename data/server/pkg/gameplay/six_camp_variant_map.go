package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local weekly rules: signup Monday 00-01, preparation 01-02, battlefield
// Monday 02-24, review until Sunday 00, then settlement. Native subevents use
// the Monday clock too; later review queries cannot produce another day's loot.
func (e *Engine) sixCampVariantFight(start int64) bool {
	return e.Sec() >= start+2*3600 && e.Sec() < start+24*3600
}
func (e *Engine) sixCampVariantGroup(v *SixCampVariantWorld, p SixCampVariantProfile, group int64) (*SixCampVariantGroup, error) {
	g := v.Groups[group]
	if g == nil {
		g = &SixCampVariantGroup{Tiles: map[int64]*SixCampVariantTile{}, Arrows: map[int64]int64{}, Contributors: map[int64]int64{}, Fly: map[int64]*SixCampVariantFly{}, Clock: v.Period, Group: group}
		v.Groups[group] = g
	}
	for _, r := range v.Unions {
		if r.Group != group {
			continue
		}
		home, err := e.sixCampVariantHome(p, r.Camp)
		if err != nil {
			return nil, err
		}
		if g.Tiles[home] == nil {
			g.Tiles[home] = &SixCampVariantTile{Camp: r.Camp, HeldAt: v.Period}
		}
	}
	if p.Map == 4 && len(g.Fly) == 0 {
		for _, r := range e.Config.Tables["SixCampTile"] {
			c := r.N("city")
			if c == 207 || c == 208 {
				id, er := e.sixCampVariantCanonical(p, r.N("tid"))
				if er != nil {
					return nil, er
				}
				g.Fly[c-206] = &SixCampVariantFly{Tile: id, Guard: 100}
			}
		}
	}
	return g, nil
}
func (e *Engine) sixCampVariantTile(g *SixCampVariantGroup, p SixCampVariantProfile, id int64) (*SixCampVariantTile, error) {
	id, err := e.sixCampVariantCanonical(p, id)
	if err != nil {
		return nil, err
	}
	t := g.Tiles[id]
	if t == nil {
		row := e.Config.Get("SixCampTile", id)
		t = &SixCampVariantTile{Guard: 100 + int64(len(row.A("npc_mod")))}
		g.Tiles[id] = t
	}
	return t, nil
}
func (e *Engine) sixCampVariantClock(v *SixCampVariantWorld, g *SixCampVariantGroup, p SixCampVariantProfile, now int64) {
	until := min(now, v.Period+10*3600)
	from := max(g.Clock, v.Period+6*3600)
	if p.Map == 3 && until > from {
		for id, t := range g.Tiles {
			if t.Camp == 0 || e.Config.Get("SixCampTile", id).N("type") != 16 {
				continue
			}
			for uid, r := range v.Unions {
				if r.Camp == t.Camp && r.Group == g.Group {
					begin := max(from, t.HeldAt)
					g.Arrows[uid] = min(int64(100000), g.Arrows[uid]+max(int64(0), (until-v.Period)/60-(begin-v.Period)/60))
					break
				}
			}
		}
	}
	g.Clock = max(g.Clock, until)
	if p.Map == 3 && now >= v.Period+18*3600 && !g.AltarDone {
		g.AltarLevels = map[int64]int64{}
		for tid, tile := range g.Tiles {
			if e.Config.Get("SixCampTile", tid).N("type") != 12 {
				continue
			}
			for id, r := range v.Unions {
				if r.Group == g.Group && r.Camp == tile.Camp {
					g.AltarLevels[id]++
					break
				}
			}
		}
		g.AltarDone = true
	}
}
func (e *Engine) sixCampVariantMilitaryTick(st *SixCampVariantPlayer) {
	until := min(e.Sec(), st.Period+24*3600)
	if until <= st.Last {
		return
	}
	elapsed := until - st.Last + st.Remainder
	st.Reserve = min(st.Capacity, st.Reserve+elapsed/60)
	st.Remainder = elapsed % 60
	if st.Reserve >= st.Capacity {
		st.Remainder = 0
	}
	st.Last = until
}

// Troops live in the shared map aggregate, so any entrant may advance all due
// marches in timestamp order within the same Store transaction. No actor's
// stale display mirror can spend or recreate troops.
func (e *Engine) sixCampVariantMarch(shared *storage.Role, v *SixCampVariantWorld, g *SixCampVariantGroup, p SixCampVariantProfile, group int64, u *UnionRegistry) error {
	// Every edge uses the same native SixCampTileType.duration as the original
	// path consumer. Resolve all entrants by time, role and soldier type.
	for {
		var troop *SixCampVariantTroop
		var st *SixCampVariantPlayer
		var owner, kind int64
		for id, pl := range v.Players {
			if pl.Group != group {
				continue
			}
			for k, t := range pl.Troops {
				if t.Path == nil || t.Path.ArriveMs > min(e.Sec(), v.Period+24*3600)*1000 {
					continue
				}
				if troop == nil || t.Path.ArriveMs < troop.Path.ArriveMs || (t.Path.ArriveMs == troop.Path.ArriveMs && (id < owner || id == owner && k < kind)) {
					troop, st, owner, kind = t, pl, id, k
				}
			}
		}
		if troop == nil {
			break
		}
		m := troop.Path
		if len(m.PathList) < 2 {
			return Deny("invalid persisted variant march")
		}
		guild := u.ForRole(owner)
		if guild == nil || guild.ID != st.Union {
			troop.Path = nil
			continue
		}
		at := m.ArriveMs
		next := m.PathList[1]
		last := len(m.PathList) == 2
		e.sixCampVariantClock(v, g, p, at/1000)
		id, err := e.sixCampVariantCanonical(p, next)
		if err != nil {
			return err
		}
		if last {
			tile, err := e.sixCampVariantTile(g, p, id)
			if err != nil {
				return err
			}
			if tile.Camp != st.Camp {
				scope := SixCampCaptureNotice{Activity: p.ID, Period: v.Period, Group: group, Union: st.Union, Player: owner, Tile: id}
				for uid, reg := range v.Unions {
					if reg.Group == group && reg.Camp == tile.Camp {
						scope.TargetUnion = uid
						break
					}
				}
				// Resolve real stationary defending armies deterministically before
				// the existing local guard. Shared troop counts are authoritative.
				ids := []int64{}
				for pid := range v.Players {
					ids = append(ids, pid)
				}
				sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
				for _, pid := range ids {
					def := v.Players[pid]
					dg := u.ForRole(pid)
					if !def.Entered || def.Group != group || def.Camp != tile.Camp || dg == nil || dg.ID != def.Union {
						continue
					}
					kinds := []int64{}
					for k := range def.Troops {
						kinds = append(kinds, k)
					}
					sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
					for _, k := range kinds {
						t := def.Troops[k]
						loc, er := e.sixCampVariantCanonical(p, t.Tile)
						if er != nil || loc != id || t.Path != nil || t.Count <= 0 || troop.Count <= 0 {
							continue
						}
						loss := min(troop.Count, t.Count)
						troop.Count -= loss
						t.Count -= loss
						st.Merit += loss
						def.Merit += loss
						duel := scope
						duel.TargetPlayer, duel.TargetUnion = pid, def.Union
						if er = sixCampArmyResult(shared, duel, kind, k, troop.Count, t.Count); er != nil {
							return er
						}
					}
				}
				loss := min(troop.Count, tile.Guard)
				troop.Count -= loss
				tile.Guard -= loss
				st.Merit += loss
				if tile.Guard == 0 && troop.Count > 0 {
					scope.Type = 3
					if err = appendSixCampNotice(shared, scope); err != nil {
						return err
					}
					tile.Camp = st.Camp
					tile.HeldAt = at / 1000
					if e.Config.Get("SixCampTile", id).N("type") == 16 {
						g.Contributors[owner] = st.Union
					}
				}
			}
			for _, fly := range g.Fly {
				if fly.Tile == id && fly.KillMS == 0 && at >= (v.Period+7*3600)*1000 && at < (v.Period+12*3600)*1000 {
					loss := min(troop.Count, fly.Guard)
					troop.Count -= loss
					fly.Guard -= loss
					st.Merit += loss
					if fly.Guard == 0 && troop.Count > 0 {
						fly.KillMS = at
						fly.Union = st.Union
						fly.Killer = owner
					}
				}
			}
			if troop.Count == 0 {
				if err = sixCampArmyResult(shared, SixCampCaptureNotice{Activity: p.ID, Period: v.Period, Group: group, Union: st.Union, Player: owner}, kind, 0, 0, 0); err != nil {
					return err
				}
			}
		}
		troop.Tile = next
		if last {
			troop.Path = nil
		} else {
			m.CurTile = next
			m.PathList = m.PathList[1:]
			m.StartMs = at
			m.ArriveMs = at + e.sixCampStepMs(next, 0)
		}
	}
	e.sixCampVariantClock(v, g, p, e.Sec())
	return nil
}
func (e *Engine) SixCampVariantCommand(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	p, ok := SixCampVariant(args.N("activityId"))
	if !ok || Get(actor, Key(2004, p.Module)) == 0 {
		return nil, Deny("variant module locked")
	}
	v, u, err := e.sixCampVariantWorld(shared, p)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	if guild == nil {
		return nil, Deny("variant actual union required")
	}
	reg := v.Unions[guild.ID]
	if reg == nil {
		return nil, Deny("variant union not registered")
	}
	if op == "getGroupScoreList" && args.N("unionId") != guild.ID {
		return nil, Deny("variant score union ownership")
	}
	st := v.Players[actor.ID]
	if st == nil {
		st = &SixCampVariantPlayer{Period: v.Period, Last: e.Sec(), Troops: map[int64]*SixCampVariantTroop{}, FlyClaimed: map[int64]bool{}}
		v.Players[actor.ID] = st
	}
	g, err := e.sixCampVariantGroup(v, p, reg.Group)
	if err != nil {
		return nil, err
	}
	save := func(data any) (any, error) {
		if g.AltarDone {
			st.AltarLevel = g.AltarLevels[st.Union]
		}
		st.TileCamps = map[int64]int64{}
		for _, row := range e.Config.Tables["SixCampTile"] {
			if row.N("mapType") == p.Map {
				id := row.N("tid")
				c, _ := e.sixCampVariantCanonical(p, id)
				if tile := g.Tiles[c]; tile != nil {
					st.TileCamps[id] = tile.Camp
				}
			}
		}
		if err := writePrivate(shared, sixCampVariantKey(p.ID, "world"), v); err != nil {
			return nil, err
		}
		return data, writePrivate(actor, sixCampVariantKey(p.ID, "player"), st)
	}
	if op == "playerBaseData" {
		return save(map[string]any{"floorGroupList": []any{map[string]any{"floorId": int64(10000), "groupCount": (v.NextRank + 5) / 6}}, "unionPosition": int64(2), "floor": int64(10000), "group": reg.Group, "camp": reg.Camp, "qualificationType": int64(1), "promotionLimit": int64(0), "selfRank": reg.Rank, "unionId": guild.ID, "hero": int64(0), "lastFloor": int64(0), "lastGroup": int64(0), "openHigh": false, "bloc": e.Config.Get("SixCampType", reg.Camp).N("bloc")})
	}
	if n := args.N("floorId"); n != 0 && n != 10000 {
		return nil, Deny("variant invalid floor")
	}
	if n := args.N("groupId"); n != 0 && n != reg.Group {
		return nil, Deny("variant other group")
	}
	if op == "enter" {
		if st.Union != 0 && st.Union != guild.ID {
			return nil, Deny("variant union changed this period")
		}
		st.Union, st.Camp, st.Group, st.Entered = guild.ID, reg.Camp, reg.Group, true
		if st.EntryAt == 0 {
			st.EntryAt = e.Sec()
		}
	}
	if op != "getGroupList" && (!st.Entered || st.Union != guild.ID || st.Group != reg.Group) {
		return nil, Deny("variant entry required")
	}
	e.sixCampVariantMilitaryTick(st)
	// Settle occupation intervals before changing ownership at an arrival.
	if err = e.sixCampVariantMarch(shared, v, g, p, reg.Group, u); err != nil {
		return nil, err
	}
	switch op {
	case "getGroupScoreList":
		metrics, er := e.sixCampVariantGroupMetrics(v, g, p, u)
		if er != nil {
			return nil, er
		}
		metric := metrics[guild.ID]
		return save(map[string]any{"groupScoreInfoList": []any{map[string]any{"floor": int64(10000), "groupId": reg.Group, "score": metric.Force, "rank": metric.Rank}}})
	case "autoUseItem":
		if args.N("count") != 0 || args["autoUseItem"] != false {
			return nil, Deny("variant automatic item use unavailable")
		}
		return save(nil)
	case "getGroupList":
		rows := []any{}
		for id, r := range v.Unions {
			if r.Group != reg.Group {
				continue
			}
			x := u.Guilds[id]
			if x == nil {
				continue
			}
			rows = append(rows, map[string]any{"unionId": id, "unionName": x.Name, "flag": x.Flag, "serverId": e.UnionServerID(x), "masterName": "", "memberNum": len(x.Members), "rank": r.Rank, "camp": r.Camp, "bloc": e.Config.Get("SixCampType", r.Camp).N("bloc"), "memberScore": int64(0), "cityScore": int64(0)})
		}
		return save(map[string]any{"groupInfoList": rows})
	case "getTileInfo", "getTileDetail", "tileTeamCount":
		data, er := e.sixCampVariantTiles(g, p, op, args)
		if er != nil {
			return nil, er
		}
		return save(data)
	case "enter", "ping":
		return save(e.sixCampVariantEntry(v, g, p, st, u, actor))
	case "syncPower":
		if e.Sec() < st.SyncCD {
			return nil, Deny("variant power cooldown")
		}
		home, er := e.sixCampVariantHome(p, st.Camp)
		if er != nil {
			return nil, er
		}
		var total int64
		for _, kind := range e.Config.Tables["SoldierType"] {
			k := kind.N("tid")
			tid := Get(actor, Key(2021, k))
			cfg := e.Config.Get("Soldier", tid)
			if cfg == nil || cfg.N("type") != k {
				continue
			}
			n := max(int64(1), int64(math.Sqrt(float64(max(int64(0), Get(actor, Key(55099, k)))))))
			t := st.Troops[k]
			if t == nil {
				t = &SixCampVariantTroop{Tile: home}
				st.Troops[k] = t
			}
			if t.Path != nil || t.Count > n {
				return nil, Deny("variant troops cannot resync")
			}
			t.Tid, t.Max = tid, n
			total += n
		}
		if total == 0 || total > 900719925474099 || st.Reserve > total*10 {
			return nil, Deny("variant capacity invalid")
		}
		st.Capacity = total * 10
		st.SyncCD = e.Sec() + 60
		return save(nil)
	case "summon", "useCavalryItem":
		if !e.sixCampVariantFight(v.Period) {
			return nil, Deny("variant recruitment phase closed")
		}
		if op == "useCavalryItem" {
			n := args.N("useCount")
			if n < 1 || n > st.Capacity-st.Reserve {
				return nil, Deny("variant reserves capacity")
			}
			if err = Spend(actor, 110193, n); err != nil {
				return nil, err
			}
			st.Reserve += n
			return save(nil)
		}
		rows, er := sixCampVariantArgsRows(args, "summonList", len(e.Config.Tables["SoldierType"]))
		if er != nil {
			return nil, er
		}
		var cost int64
		for _, r := range rows {
			t := st.Troops[r.N("soldierType")]
			n := r.N("count")
			if t == nil || t.Path != nil || n > t.Max-t.Count || Get(actor, Key(2021, r.N("soldierType"))) != t.Tid {
				return nil, Deny("variant troop ownership or capacity")
			}
			cost += n
		}
		if cost > st.Reserve {
			return nil, Deny("variant reserves insufficient")
		}
		for _, r := range rows {
			st.Troops[r.N("soldierType")].Count += r.N("count")
		}
		st.Reserve -= cost
		return save(nil)
	case "move":
		if !e.sixCampVariantFight(v.Period) {
			return nil, Deny("variant battle phase closed")
		}
		kind := args.N("soldierType")
		t := st.Troops[kind]
		raw := args.A("pathList")
		if t == nil || t.Count < 1 || t.Path != nil || len(raw) < 2 || len(raw) > 500 {
			return nil, Deny("variant troop or path unavailable")
		}
		path := []int64{}
		seen := map[int64]bool{}
		for i, x := range raw {
			id := gameconfig.Number(x)
			row := e.Config.Get("SixCampTile", id)
			if row == nil || row.N("mapType") != p.Map || seen[id] {
				return nil, Deny("variant path invalid")
			}
			if i > 0 && !sixCampNear(e.Config.Get("SixCampTile", path[i-1]), row) {
				return nil, Deny("variant nonadjacent path")
			}
			if i > 0 && i < len(raw)-1 && row.N("ignore_pathFinding") == 0 {
				tile, er := e.sixCampVariantTile(g, p, id)
				if er != nil {
					return nil, er
				}
				if tile.Camp != st.Camp {
					return nil, Deny("variant hostile intermediate tile")
				}
			}
			path = append(path, id)
			seen[id] = true
		}
		a, er := e.sixCampVariantCanonical(p, path[0])
		if er != nil {
			return nil, er
		}
		b, er := e.sixCampVariantCanonical(p, t.Tile)
		if er != nil || a != b {
			return nil, Deny("variant path origin mismatch")
		}
		duration := int64(0)
		for _, step := range path[:len(path)-1] {
			duration += e.sixCampStepMs(step, 0)
		}
		if e.Sec()*1000+duration >= (v.Period+24*3600)*1000 {
			return nil, Deny("variant march exceeds battlefield closure")
		}
		t.Path = &SixCampPathInfo{PlayerID: actor.ID, SoldierType: kind, CurTile: path[0], StartMs: e.Sec() * 1000, ArriveMs: e.Sec()*1000 + e.sixCampStepMs(path[0], 0), PathList: path}
		return save(map[string]any{"pathInfo": t.Path})
	}
	data, er := e.sixCampVariantRewards(v, g, p, st, actor, op, args)
	if er != nil {
		return nil, er
	}
	return save(data)
}
func (e *Engine) sixCampVariantEntry(v *SixCampVariantWorld, g *SixCampVariantGroup, p SixCampVariantProfile, st *SixCampVariantPlayer, u *UnionRegistry, actor *storage.Role) any {
	tiles, states, camps, mine, fly := []any{}, []any{}, []any{}, []any{}, []any{}
	for _, r := range e.Config.Tables["SixCampTile"] {
		if r.N("mapType") != p.Map {
			continue
		}
		id := r.N("tid")
		canonical, _ := e.sixCampVariantCanonical(p, id)
		camp := int64(0)
		if t := g.Tiles[canonical]; t != nil {
			camp = t.Camp
		}
		tiles = append(tiles, map[string]any{"tileTid": id, "camp": camp})
		states = append(states, map[string]any{"tileTid": id, "inFight": false})
	}
	for id, r := range v.Unions {
		if r.Group != st.Group {
			continue
		}
		x := u.Guilds[id]
		if x == nil {
			continue
		}
		camps = append(camps, map[string]any{"type": r.Camp, "unionId": id, "unionName": x.Name, "name": x.Name, "flag": x.Flag, "leaderId": x.Leader, "score": int64(0), "bloc": e.Config.Get("SixCampType", r.Camp).N("bloc")})
	}
	kinds := []int64{}
	for k := range st.Troops {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	for _, k := range kinds {
		t := st.Troops[k]
		if t.Path != nil {
			mine = append(mine, *t.Path)
		} else {
			mine = append(mine, SixCampPathInfo{PlayerID: actor.ID, SoldierType: k, CurTile: t.Tile, PathList: []int64{}})
		}
	}
	for id, f := range g.Fly {
		name := ""
		if x := u.Guilds[f.Union]; x != nil {
			name = x.Name
		}
		fly = append(fly, map[string]any{"flyGeneralId": id, "tileTid": f.Tile, "killMs": f.KillMS, "unionId": f.Union, "unionName": name, "masterName": ""})
	}
	back := false
	if p.Map == 5 {
		for tid, t := range g.Tiles {
			if e.Config.Get("SixCampTile", tid).N("type") == 20 && t.Camp > 0 {
				back = true
				break
			}
		}
	}
	return map[string]any{"teamPathList": []any{}, "tileInfoList": tiles, "tileStateList": states, "campInfoList": camps, "myTeamList": mine, "flyGeneralInfoList": fly, "fightStartTime": (v.Period + 2*3600) * 1000, "backHome": back, "firstSync": len(st.Troops) == 0, "floorId": int64(10000), "groupId": st.Group}
}
