package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Peak arrival events are ordered globally, independently of the polling player.
// The transaction caller must hold every entered role and the shared world.
func (e *Engine) SixCampPeakBattleClock(shared *storage.Role, players map[string]*storage.Role) error {
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	military := map[int64]*SixCampPeakMilitary{}
	previousMerit := map[int64]int64{}
	for id, entry := range v.Entered {
		p := players[entry.Account]
		if p == nil {
			return Deny("peak entrants changed; retry")
		}
		if p.ID != id {
			return Deny("peak entrant identity changed")
		}
		g := u.ForRole(id)
		if g == nil || g.ID != entry.Union {
			continue
		}
		m, er := e.sixCampPeakMilitary(p)
		if er != nil {
			return er
		}
		if m.Union == g.ID && m.Period == v.Period {
			military[id] = m
			previousMerit[id] = m.Merit
		}
	}
	if err = e.sixCampPeakSyncCommands(shared, military); err != nil {
		return err
	}
	e.sixCampPeakSyncPreTeams(v, military)
	for {
		auto, er := e.sixCampPeakNextAuto(v, military, players)
		if er != nil {
			return er
		}
		keys := []string{}
		for k, march := range v.Marches {
			if len(march.Info.PathList) > 1 && march.Info.ArriveMs <= e.sixCampNowMS() {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 && auto == nil {
			break
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := v.Marches[keys[i]].Info, v.Marches[keys[j]].Info
			if a.ArriveMs != b.ArriveMs {
				return a.ArriveMs < b.ArriveMs
			}
			if a.PlayerID != b.PlayerID {
				return a.PlayerID < b.PlayerID
			}
			return a.SoldierType < b.SoldierType
		})
		if auto != nil && (len(keys) == 0 || auto.at <= v.Marches[keys[0]].Info.ArriveMs) {
			for id, state := range military {
				if err = e.sixCampPeakAutoTick(v, state, players[v.Entered[id].Account], auto.at/1000); err != nil {
					return err
				}
			}
			if err = e.sixCampPeakDispatchAuto(v, military[auto.pid], players[v.Entered[auto.pid].Account], auto); err != nil {
				return err
			}
			continue
		}
		march := v.Marches[keys[0]]
		info := &march.Info
		m := military[info.PlayerID]
		if m == nil || m.Union != march.UnionID {
			delete(v.Marches, keys[0])
			continue
		}
		troop := m.Troops[info.SoldierType]
		if troop == nil || troop.Count <= 0 {
			return Deny("peak arriving army missing")
		}
		at := info.ArriveMs
		if at >= (v.Period+144*3600)*1000 {
			return Deny("peak arrival outside activity")
		}
		for id, state := range military {
			if err = e.sixCampPeakAutoTick(v, state, players[v.Entered[id].Account], at/1000); err != nil {
				return err
			}
		}
		info.StartMs = at
		info.CurTile = info.PathList[1]
		info.PathList = info.PathList[1:]
		troop.Home = info.CurTile
		troop.ArrivedAt = at / 1000
		if len(info.PathList) > 1 {
			info.ArriveMs += e.sixCampStepMs(info.PathList[0], info.SpeedUpCount)
			continue
		}
		info.ArriveMs = 0
		info.PathList = []int64{}
		troop.Moving = false
		tileID, er := e.sixCampPeakCanonicalTile(troop.Home)
		if er != nil {
			return er
		}
		tile, er := e.sixCampPeakEnsureTile(v, m, tileID)
		if er != nil {
			return er
		}
		if tile.Camp != m.Camp {
			if at < (v.Period+26*3600)*1000 {
				return Deny("peak battle phase not started")
			}
			if er = e.sixCampPeakResolve(shared, v, military, u, info.PlayerID, info.SoldierType, tile, at); er != nil {
				return er
			}
			info.CurTile = troop.Home
		}
		for id, state := range military {
			if err = e.sixCampPeakAutoTick(v, state, players[v.Entered[id].Account], at/1000); err != nil {
				return err
			}
		}
	}
	for id, state := range military {
		if err = e.sixCampPeakAutoTick(v, state, players[v.Entered[id].Account], e.Sec()); err != nil {
			return err
		}
	}
	v.UnifiedCamp = 0
	for _, m := range military {
		v.UnifiedCamp, err = e.sixCampPeakUnified(v, m)
		if err != nil {
			return err
		}
		break
	}
	e.sixCampPeakSyncPreTeams(v, military)
	v.Defenders = map[int64][]int64{}
	for tileID, tile := range v.Tiles {
		ids := []int64{}
		for id, m := range military {
			if m.Camp != tile.Camp {
				continue
			}
			for _, t := range m.Troops {
				loc, er := e.sixCampPeakCanonicalTile(t.Home)
				if er == nil && loc == tileID && !t.Moving && t.Count > 0 {
					ids = append(ids, id)
					break
				}
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		v.Defenders[tileID] = ids
	}
	for id, m := range military {
		if err = e.sixCampPeakGrantMerit(players[v.Entered[id].Account], m.Merit-previousMerit[id]); err != nil {
			return err
		}
		for tileID, tile := range v.Tiles {
			for _, row := range e.Config.Tables["SixCampTile"] {
				if row.N("mapType") == 2 && (row.N("tid") == tileID || (row.N("city") != 0 && row.N("city") == e.Config.Get("SixCampTile", tileID).N("city"))) {
					m.TileCamps[row.N("tid")] = tile.Camp
				}
			}
		}
		if err = writePrivate(players[v.Entered[id].Account], "six-camp-peak:military", m); err != nil {
			return err
		}
	}
	if err = e.sixCampPeakFinalizeImperial(shared, v, players); err != nil {
		return err
	}
	return writePrivate(shared, "six-camp-peak:map", v)
}

func (e *Engine) sixCampPeakEnsureTile(v *SixCampPeakMapState, m *SixCampPeakMilitary, id int64) (*SixCampTileState, error) {
	if tile := v.Tiles[id]; tile != nil {
		return tile, nil
	}
	tile := &SixCampTileState{Tile: id, Camp: m.TileCamps[id], WallHP: 100, InitializedAt: e.Sec(), NPCs: []SixCampNPCUnit{}}
	for i, n := range e.Config.Get("SixCampTile", id).A("npc_mod") {
		if e.Config.Get("SixCampNpc", gameconfig.Number(n)) == nil {
			return nil, Deny("peak NPC config missing")
		}
		tile.NPCs = append(tile.NPCs, SixCampNPCUnit{Index: int64(i), Num: 1, MaxHP: 1})
	}
	v.Tiles[id] = tile
	return tile, nil
}

func (e *Engine) sixCampPeakResolve(shared *storage.Role, v *SixCampPeakMapState, all map[int64]*SixCampPeakMilitary, unions *UnionRegistry, pid, kind int64, tile *SixCampTileState, at int64) error {
	m := all[pid]
	troop := m.Troops[kind]
	before, remaining := troop.Count, troop.Count
	oldCamp := tile.Camp
	noticeScope := SixCampCaptureNotice{Period: v.Period, Activity: 815, Union: m.Union, Player: pid, Tile: tile.Tile}
	roster, rosterErr := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if rosterErr != nil {
		return rosterErr
	}
	if roster != nil {
		for i, candidate := range roster.Candidates {
			if i < 12 && int64(101+i) == oldCamp {
				noticeScope.TargetUnion = candidate.UnionID
				break
			}
		}
	}
	if len(v.MapRecords) == 0 {
		if er := e.sixCampPeakRecordSnapshot(v, m, at); er != nil {
			return er
		}
	}
	defenders := []any{}
	lossInfo := func(id, k, tid, pre, loss int64) map[string]any {
		return map[string]any{"playerId": id, "soldierType": k, "soldierTid": tid, "preCount": pre, "lossCount": loss, "totalCount": pre}
	}
	// Local deterministic attrition: enrolled defenders first, then other real troops, NPCs and wall.
	for _, entry := range sixCampPeakPreOrder(all) {
		id, k := entry.id, entry.kind
		def := all[id]
		if def.Camp != tile.Camp {
			continue
		}
		t := def.Troops[k]
		loc, er := e.sixCampPeakCanonicalTile(t.Home)
		if er != nil || loc != tile.Tile || t.Moving || t.Count == 0 {
			continue
		}
		pre := t.Count
		attackerPre := remaining
		loss := min(pre, remaining)
		remaining -= loss
		t.Count -= loss
		if loss > 0 {
			duel := noticeScope
			duel.TargetPlayer, duel.TargetUnion = id, def.Union
			if er := sixCampArmyResult(shared, duel, kind, k, remaining, t.Count); er != nil {
				return er
			}
			a, b := lossInfo(pid, kind, troop.Tid, attackerPre, loss), lossInfo(id, k, t.Tid, pre, loss)
			sixCampPeakAppendReport(v, pid, at, tile.Tile, loss, a, map[string]any{"soldierLoss": b})
			if er := sixCampPeakAddMerit(m, loss); er != nil {
				return er
			}
			sixCampPeakAppendReport(v, id, at, tile.Tile, loss, b, map[string]any{"soldierLoss": a})
			if er := sixCampPeakAddMerit(def, loss); er != nil {
				return er
			}
		}
		defenders = append(defenders, map[string]any{"camp": tile.Camp, "newTeam": true, "quit": t.Count == 0, "lossInfo": lossInfo(id, k, t.Tid, pre, loss)})
		if t.Count == 0 {
			t.Home, er = e.sixCampPeakHome(def.Camp)
			if er != nil {
				return er
			}
			t.ArrivedAt = at / 1000
			if march := v.Marches[sixCampMarchKey(id, k)]; march != nil {
				march.Info.CurTile = t.Home
			}
		}
	}
	for i := range tile.NPCs {
		npc := &tile.NPCs[i]
		pre := npc.Num * npc.MaxHP
		loss := min(pre, remaining)
		remaining -= loss
		npc.Num = pre - loss
		npc.MaxHP = 1
		npcCfg := e.Config.Get("SixCampNpc", gameconfig.Number(e.Config.Get("SixCampTile", tile.Tile).A("npc_mod")[i]))
		soldier := npcCfg.N("soldier")
		if loss > 0 {
			sixCampPeakAppendReport(v, pid, at, tile.Tile, loss, lossInfo(pid, kind, troop.Tid, remaining+loss, loss), map[string]any{"soldierLoss": lossInfo(-int64(100+i), e.Config.Get("Soldier", soldier).N("type"), soldier, pre, loss)})
			if er := sixCampPeakAddMerit(m, loss); er != nil {
				return er
			}
		}
		defenders = append(defenders, map[string]any{"camp": tile.Camp, "newTeam": true, "quit": npc.Num == 0, "lossInfo": lossInfo(-int64(100+i), e.Config.Get("Soldier", soldier).N("type"), soldier, pre, loss)})
	}
	if e.Config.Get("SixCampTile", tile.Tile).N("city") == 0 {
		tile.WallHP = 0
	}
	wallBefore := tile.WallHP
	wallLoss := min(tile.WallHP, remaining)
	tile.WallHP -= wallLoss
	remaining -= wallLoss
	if wallLoss > 0 {
		sixCampPeakAppendReport(v, pid, at, tile.Tile, wallLoss, lossInfo(pid, kind, troop.Tid, remaining+wallLoss, wallLoss), map[string]any{"wallLoss": map[string]any{"initWallHp": wallBefore, "wallHp": tile.WallHP}})
		if er := sixCampPeakAddMerit(m, wallLoss); er != nil {
			return er
		}
	}
	captured := remaining > 0 && tile.WallHP == 0
	if captured {
		tile.Camp = m.Camp
		noticeScope.Type = 3
		if er := appendSixCampNotice(shared, noticeScope); er != nil {
			return er
		}
		if oldCamp != tile.Camp {
			if er := e.sixCampPeakRecordSnapshot(v, m, at); er != nil {
				return er
			}
		}
	}
	if city := e.Config.Get("SixCampTile", tile.Tile).N("city"); city != 0 {
		if err := sixCampPeakAppendCity(shared, v, unions, m.Union, oldCamp, at, city, captured); err != nil {
			return err
		}
	}
	troop.Count = remaining
	if remaining == 0 {
		reset := noticeScope
		reset.TargetPlayer = 0
		if er := sixCampArmyResult(shared, reset, kind, 0, 0, 0); er != nil {
			return er
		}
		home, er := e.sixCampPeakHome(m.Camp)
		if er != nil {
			return er
		}
		troop.Home = home
		troop.ArrivedAt = at / 1000
	}
	if v.Battles == nil {
		v.Battles = map[int64]*SixCampBattleRecord{}
	}
	round := int64(1)
	if old := v.Battles[tile.Tile]; old != nil {
		round = old.Round + 1
	}
	frame := map[string]any{"round": round, "fightStartMs": at, "camp": tile.Camp, "wallHp": tile.WallHP, "wallEndurance": wallBefore - wallLoss, "attackerTeamCount": 1, "defenderTeamCount": len(defenders), "attackerList": []any{map[string]any{"camp": m.Camp, "newTeam": true, "quit": remaining == 0, "lossInfo": lossInfo(pid, kind, troop.Tid, before, before-remaining)}}, "defenderList": defenders, "captured": captured}
	v.Battles[tile.Tile] = &SixCampBattleRecord{AtMS: at, Tile: tile.Tile, Round: round, Frame: frame}
	return nil
}

func (e *Engine) SixCampPeakFight(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 815 {
		return nil, Deny("unknown peak activity")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Entered[actor.ID].Union != g.ID {
		return nil, Deny("peak map entry required")
	}
	id, err := e.sixCampPeakCanonicalTile(args.N("tileTid"))
	if err != nil {
		return nil, err
	}
	if v.Battles[id] == nil {
		return nil, Deny("peak no recorded battle")
	}
	return v.Battles[id].Frame, nil
}

type SixCampPeakBattlePush struct {
	World            string
	Period, ViewerID int64
	Defenders        bool
	Groups           map[int64][]int64
}

func (p *SixCampPeakBattlePush) SharedAccount() string { return p.World }
func (p *SixCampPeakBattlePush) Refresh(shared *storage.Role) (int, any, error) {
	v, err := readPrivate[*SixCampPeakMapState](shared, "six-camp-peak:map")
	if err != nil {
		return 0, nil, err
	}
	if v == nil || v.Period != p.Period {
		return 0, nil, nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, nil, err
	}
	g := u.ForRole(p.ViewerID)
	if g == nil || v.Entered[p.ViewerID].Union != g.ID {
		return 0, nil, nil
	}
	list := []any{}
	ids := []int64{}
	for id := range v.Tiles {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if p.Defenders {
			members := append([]int64{}, v.Defenders[id]...)
			list = append(list, map[string]any{"tileTid": id, "playerIds": members})
		} else {
			tiles := p.Groups[id]
			if len(tiles) == 0 {
				tiles = []int64{id}
			}
			for _, t := range tiles {
				list = append(list, map[string]any{"tileTid": t, "newCamp": v.Tiles[id].Camp})
			}
		}
	}
	if p.Defenders {
		return 10230003, map[string]any{"defenderInfoList": list}, nil
	}
	return 10230001, map[string]any{"changeTileList": list, "backHome": v.UnifiedCamp > 0}, nil
}

type SixCampPeakBattleNotice struct {
	Account string
	OpCode  int
	Data    *SixCampPeakBattlePush
}

func (e *Engine) SixCampPeakBattleNotifications(shared *storage.Role, world string) ([]SixCampPeakBattleNotice, error) {
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	groups := map[int64][]int64{}
	for _, r := range e.Config.Tables["SixCampTile"] {
		if r.N("mapType") == 2 {
			id, er := e.sixCampPeakCanonicalTile(r.N("tid"))
			if er != nil {
				return nil, er
			}
			groups[id] = append(groups[id], r.N("tid"))
		}
	}
	out := []SixCampPeakBattleNotice{}
	for id, entry := range v.Entered {
		for _, def := range []bool{false, true} {
			p := &SixCampPeakBattlePush{World: world, Period: v.Period, ViewerID: id, Defenders: def, Groups: groups}
			op, _, er := p.Refresh(shared)
			if er != nil {
				return nil, er
			}
			if op != 0 {
				out = append(out, SixCampPeakBattleNotice{Account: entry.Account, OpCode: op, Data: p})
			}
		}
	}
	return out, nil
}
