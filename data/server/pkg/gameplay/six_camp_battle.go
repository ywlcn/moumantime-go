package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"time"
)

// A battle is resolved at its arrival event time. Polling only replays pending
// events; it never creates a battle, a reward, or an extra unit of damage.
type SixCampBattleRecord struct {
	AtMS, Tile, Round int64
	Frame             map[string]any
}
type SixCampBattles struct {
	Rows map[int64]*SixCampBattleRecord
}

func (e *Engine) SixCampGroupClock(shared, actor *storage.Role, players []*storage.Role) error {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	guild := u.ForRole(actor.ID)
	if guild == nil || v.Unions[guild.ID] == nil {
		return Deny("six camp real group required")
	}
	group := v.Unions[guild.ID].Group
	all := map[string]*storage.Role{}
	for _, r := range append([]*storage.Role{actor}, players...) {
		all[r.Account] = r
	}
	for uid, reg := range v.Unions {
		if reg.Group != group || u.Guilds[uid] == nil {
			continue
		}
		for _, member := range u.Guilds[uid].Members {
			if all[member.Account] == nil {
				return Deny("six camp event participants changed")
			}
		}
	}
	marches, err := e.sixCampMarches(shared)
	if err != nil {
		return err
	}
	for {
		keys := []string{}
		for key, march := range marches.Rows {
			if march.Group == group && len(march.Info.PathList) > 1 && march.Info.ArriveMs <= e.sixCampNowMS() {
				keys = append(keys, key)
			}
		}
		autoEvent, er := e.sixCampNextAutomatic(all, u, v)
		if er != nil {
			return er
		}
		if len(keys) == 0 && autoEvent == nil {
			break
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := marches.Rows[keys[i]], marches.Rows[keys[j]]
			if a.Info.ArriveMs != b.Info.ArriveMs {
				return a.Info.ArriveMs < b.Info.ArriveMs
			}
			if a.Info.PlayerID != b.Info.PlayerID {
				return a.Info.PlayerID < b.Info.PlayerID
			}
			return a.Info.SoldierType < b.Info.SoldierType
		})
		useAuto := autoEvent != nil
		if useAuto && len(keys) > 0 {
			next := marches.Rows[keys[0]].Info
			useAuto = autoEvent.AtMS < next.ArriveMs || (autoEvent.AtMS == next.ArriveMs && (autoEvent.Actor.ID < next.PlayerID || (autoEvent.Actor.ID == next.PlayerID && autoEvent.Kind < next.SoldierType)))
		}
		if useAuto {
			clock := *e
			clock.Now = func() time.Time { return time.UnixMilli(autoEvent.AtMS) }
			for _, player := range all {
				owner := u.ForRole(player.ID)
				if owner != nil && v.EnteredUnion[player.ID] == owner.ID {
					if err = clock.sixCampAutoWorldMilitarySync(shared, player); err != nil {
						return err
					}
				}
			}
			r, kind := autoEvent.Actor, autoEvent.Kind
			path := e.sixCampAutomaticPath(r, kind, autoEvent.State.Targets[kind])
			if len(path) < 2 || Get(r, Key(19147, kind)) <= 0 {
				r.Set(Key(32147, kind), false)
			} else {
				marches.Rows[sixCampMarchKey(r.ID, kind)] = &SixCampMarch{Account: r.Account, UnionID: autoEvent.UnionID, Group: group, Period: v.Period, Info: SixCampPathInfo{PlayerID: r.ID, SoldierType: kind, CurTile: path[0], StartMs: autoEvent.AtMS, ArriveMs: autoEvent.AtMS + e.sixCampStepMs(path[0], 0), PathList: path}}
				r.Set(Key(37147, kind), 1)
				if err = clock.sixCampApplyAutoSpeed(r, marches.Rows[sixCampMarchKey(r.ID, kind)]); err != nil {
					return err
				}
			}
			autoEvent.State.ReadyMS[kind] = 0
			if err = writePrivate(r, "six-camp:automatic-goals", autoEvent.State); err != nil {
				return err
			}
			continue
		}
		key := keys[0]
		march := marches.Rows[key]
		r := all[march.Account]
		owner := u.ForRole(march.Info.PlayerID)
		if owner == nil || owner.ID != march.UnionID || v.Unions[owner.ID] == nil || v.Unions[owner.ID].Group != group || v.EnteredUnion[march.Info.PlayerID] != owner.ID {
			delete(marches.Rows, key)
			if r != nil {
				r.Set(Key(37147, march.Info.SoldierType), 0)
			}
			continue
		}
		if r == nil {
			return Deny("six camp march participant missing")
		}
		info := &march.Info
		eventMS := info.ArriveMs
		eventEngine := *e
		eventEngine.Now = func() time.Time { return time.UnixMilli(eventMS) }
		for _, player := range all {
			owner := u.ForRole(player.ID)
			if owner == nil || v.EnteredUnion[player.ID] != owner.ID {
				continue
			}
			if err = eventEngine.sixCampAutoWorldMilitarySync(shared, player); err != nil {
				return err
			}
		}
		if err = e.sixCampHomeSettle(shared, all, eventMS); err != nil {
			return err
		}
		info.StartMs = eventMS
		info.CurTile = info.PathList[1]
		info.PathList = info.PathList[1:]
		r.Set(Key(44147, info.SoldierType), info.CurTile)
		if len(info.PathList) > 1 {
			info.ArriveMs += e.sixCampStepMs(info.PathList[0], info.SpeedUpCount)
			continue
		}
		info.ArriveMs = 0
		info.PathList = []int64{}
		r.Set(Key(37147, info.SoldierType), 0)
		if err = e.sixCampResolveArrival(shared, r, all, info.SoldierType, info.CurTile, eventMS); err != nil {
			return err
		}
		if err = eventEngine.sixCampAutoWorldMilitarySync(shared, r); err != nil {
			return err
		}
		for _, player := range all {
			owner := u.ForRole(player.ID)
			if owner != nil && v.EnteredUnion[player.ID] == owner.ID {
				if err = e.sixCampMarkAutomaticHome(player, owner.ID, eventMS); err != nil {
					return err
				}
			}
		}
		info.CurTile = Get(r, Key(44147, info.SoldierType))
	}
	if err = e.sixCampHomeSettle(shared, all, e.sixCampNowMS()); err != nil {
		return err
	}
	for _, player := range all {
		owner := u.ForRole(player.ID)
		if owner != nil && v.EnteredUnion[player.ID] == owner.ID {
			if err = e.sixCampAutoWorldMilitarySync(shared, player); err != nil {
				return err
			}
		}
		if err = e.SixCampProjectTiles(shared, player, nil); err != nil {
			return err
		}
	}
	for _, march := range marches.Rows {
		if r := all[march.Account]; r != nil && len(march.Info.PathList) == 0 {
			march.Info.CurTile = Get(r, Key(44147, march.Info.SoldierType))
		}
	}
	if err = e.sixCampSyncPreTeams(shared, all, marches); err != nil {
		return err
	}
	return e.saveSixCampMarches(shared, marches)
}

func (e *Engine) sixCampResolveArrival(shared, actor *storage.Role, players map[string]*storage.Role, kind, tileID, eventMS int64) error {
	tile, state, key, err := e.sixCampTileState(shared, actor, tileID)
	if err != nil {
		return err
	}
	camp := Get(actor, 26147)
	if tile.Camp == camp {
		return nil
	}
	// Local normalized attrition: every defending soldier and every wall HP
	// absorbs one attacking soldier. This uses persistent counts, not a mock win.
	before := Get(actor, Key(19147, kind))
	remaining := before
	if before <= 0 {
		return Deny("six camp arriving army has no soldiers")
	}
	defenders := []any{}
	defenderCamp := tile.Camp
	var score int64
	resolveNPC := func() error {
		for index := range tile.NPCs {
			npc := &tile.NPCs[index]
			pre := npc.Num * npc.MaxHP
			loss := min(pre, remaining)
			remaining -= loss
			score += loss
			npc.Num = pre - loss
			npc.MaxHP = 1
			soldier := e.Config.Get("SixCampNpc", gameconfig.Number(e.Config.Get("SixCampTile", tile.Tile).A("npc_mod")[index])).N("soldier")
			defenders = append(defenders, map[string]any{"camp": tile.Camp, "newTeam": true, "quit": pre == loss, "lossInfo": map[string]any{"playerId": -int64(100 + index), "soldierType": e.Config.Get("Soldier", soldier).N("type"), "soldierTid": soldier, "preCount": pre, "lossCount": loss, "totalCount": pre}})
			if loss > 0 {
				if err = e.sixCampAppendPersonal(shared, actor.ID, map[string]any{"time": eventMS / 1000, "tileTid": tile.Tile, "score": loss, "myLossInfo": sixCampReportLoss(actor, kind, remaining+loss, loss, before), "enemyLossInfo": map[string]any{"soldierLoss": defenders[len(defenders)-1].(map[string]any)["lossInfo"]}}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	v, unions, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	attackerGuild := unions.ForRole(actor.ID)
	noticeScope := SixCampCaptureNotice{Period: v.Period, Activity: 812, Group: v.Unions[attackerGuild.ID].Group, Union: attackerGuild.ID, Player: actor.ID, Tile: tile.Tile}
	for id, reg := range v.Unions {
		if reg.Group == noticeScope.Group && reg.Camp == defenderCamp {
			noticeScope.TargetUnion = id
			break
		}
	}
	ordered := []*storage.Role{}
	for _, player := range players {
		ordered = append(ordered, player)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	queued, queueKey, err := e.sixCampPreTeams(shared)
	if err != nil {
		return err
	}
	consumed := map[string]bool{}
	for phase := 0; phase < 2; phase++ {
		if phase == 1 {
			if err = resolveNPC(); err != nil {
				return err
			}
		}
		for _, defender := range ordered {
			guild := unions.ForRole(defender.ID)
			if guild == nil || v.Unions[guild.ID] == nil || v.EnteredUnion[defender.ID] != guild.ID || v.Unions[guild.ID].Camp != tile.Camp {
				continue
			}
			for _, kindRow := range e.Config.Tables["SoldierType"] {
				defKind := kindRow.N("tid")
				at, er := e.sixCampCanonicalTile(Get(defender, Key(44147, defKind)))
				pre := Get(defender, Key(19147, defKind))
				if er != nil || at != tile.Tile || pre <= 0 || Get(defender, Key(37147, defKind)) != 0 {
					continue
				}
				queueEntry, priority := queued[sixCampMarchKey(defender.ID, defKind)]
				priority = priority && queueEntry.Union == guild.ID && queueEntry.Tile == tile.Tile
				if priority != (phase == 0) {
					continue
				}
				loss := min(pre, remaining)
				if priority && loss > 0 {
					consumed[sixCampMarchKey(defender.ID, defKind)] = true
				}
				remaining -= loss
				score += loss
				defender.Set(Key(19147, defKind), pre-loss)
				defenders = append(defenders, map[string]any{"camp": tile.Camp, "newTeam": true, "quit": pre == loss, "lossInfo": map[string]any{"playerId": defender.ID, "soldierType": defKind, "soldierTid": Get(defender, Key(20147, defKind)), "preCount": pre, "lossCount": loss, "totalCount": pre}})
				if loss > 0 {
					duel := noticeScope
					duel.TargetPlayer, duel.TargetUnion = defender.ID, guild.ID
					if err = sixCampArmyResult(shared, duel, kind, defKind, remaining, pre-loss); err != nil {
						return err
					}
					attackerLoss := sixCampReportLoss(actor, kind, remaining+loss, loss, before)
					defenderLoss := sixCampReportLoss(defender, defKind, pre, loss, pre)
					if err = e.sixCampAppendPersonal(shared, actor.ID, map[string]any{"time": eventMS / 1000, "tileTid": tile.Tile, "score": loss, "myLossInfo": attackerLoss, "enemyLossInfo": map[string]any{"soldierLoss": defenderLoss}}); err != nil {
						return err
					}
					if err = e.sixCampGrantScore(defender, loss); err != nil {
						return err
					}
					if err = e.sixCampAppendPersonal(shared, defender.ID, map[string]any{"time": eventMS / 1000, "tileTid": tile.Tile, "score": loss, "myLossInfo": defenderLoss, "enemyLossInfo": map[string]any{"soldierLoss": attackerLoss}}); err != nil {
						return err
					}
				}
				if pre == loss {
					defender.Set(Key(44147, defKind), 0)
					if er = e.SixCampRepairSoldierHomes(defender); er != nil {
						return er
					}
				}
			}
		}
	}
	for id := range consumed {
		delete(queued, id)
	}
	if err = writePrivate(shared, queueKey, queued); err != nil {
		return err
	}
	if e.Config.Get("SixCampTile", tile.Tile).N("city") == 0 {
		tile.WallHP = 0
	}
	wallBefore := tile.WallHP
	wallLoss := min(tile.WallHP, remaining)
	remaining -= wallLoss
	tile.WallHP -= wallLoss
	score += wallLoss
	if wallLoss > 0 {
		if err = e.sixCampAppendPersonal(shared, actor.ID, map[string]any{"time": eventMS / 1000, "tileTid": tile.Tile, "score": wallLoss, "myLossInfo": sixCampReportLoss(actor, kind, remaining+wallLoss, wallLoss, before), "enemyLossInfo": map[string]any{"wallLoss": map[string]any{"initWallHp": wallBefore, "wallHp": tile.WallHP}}}); err != nil {
			return err
		}
	}
	captured := remaining > 0 && tile.WallHP == 0
	if captured {
		tile.Camp = camp
	}
	if city := e.Config.Get("SixCampTile", tile.Tile).N("city"); city > 0 {
		attackerUnion := unions.ForRole(actor.ID)
		var enemyUnion *UnionData
		for id, reg := range v.Unions {
			if reg.Group == v.Unions[attackerUnion.ID].Group && reg.Camp == defenderCamp {
				enemyUnion = unions.Guilds[id]
				break
			}
		}
		enemyID := int64(0)
		enemyName := ""
		if enemyUnion != nil {
			enemyID = enemyUnion.ID
			enemyName = enemyUnion.Name
		}
		if err = e.sixCampAppendCity(shared, attackerUnion.ID, map[string]any{"time": eventMS / 1000, "city": city, "type": 1, "result": captured, "enemyUnionId": enemyID, "enemyUnionName": enemyName}); err != nil {
			return err
		}
		if enemyUnion != nil {
			if err = e.sixCampAppendCity(shared, enemyUnion.ID, map[string]any{"time": eventMS / 1000, "city": city, "type": 2, "result": !captured, "enemyUnionId": attackerUnion.ID, "enemyUnionName": attackerUnion.Name}); err != nil {
				return err
			}
		}
	}
	actor.Set(Key(19147, kind), remaining)
	if remaining == 0 {
		reset := noticeScope
		reset.TargetPlayer = 0
		if err = sixCampArmyResult(shared, reset, kind, 0, 0, 0); err != nil {
			return err
		}
		actor.Set(Key(44147, kind), 0)
		if err = e.SixCampRepairSoldierHomes(actor); err != nil {
			return err
		}
	}
	if score > 0 {
		if err = e.sixCampGrantScore(actor, score); err != nil {
			return err
		}
	}
	battleKey := fmt.Sprintf("six-camp:battles:%s", key)
	battles, err := readPrivate[*SixCampBattles](shared, battleKey)
	if err != nil {
		return err
	}
	if battles == nil {
		battles = &SixCampBattles{Rows: map[int64]*SixCampBattleRecord{}}
	}
	round := int64(1)
	if old := battles.Rows[tile.Tile]; old != nil {
		round = old.Round + 1
	}
	frame := map[string]any{"round": round, "fightStartMs": eventMS, "camp": tile.Camp, "wallHp": tile.WallHP, "wallEndurance": wallBefore - wallLoss, "attackerTeamCount": 1, "defenderTeamCount": len(defenders), "attackerList": []any{map[string]any{"camp": camp, "newTeam": true, "quit": remaining == 0, "lossInfo": map[string]any{"playerId": actor.ID, "soldierType": kind, "soldierTid": Get(actor, Key(20147, kind)), "preCount": before, "lossCount": before - remaining, "totalCount": before}}}, "defenderList": defenders, "captured": captured}
	battles.Rows[tile.Tile] = &SixCampBattleRecord{AtMS: eventMS, Tile: tile.Tile, Round: round, Frame: frame}
	if err = writePrivate(shared, battleKey, battles); err != nil {
		return err
	}
	if err = writePrivate(shared, key, state); err != nil {
		return err
	}
	if captured {
		noticeScope.Type = 3
		if err = appendSixCampNotice(shared, noticeScope); err != nil {
			return err
		}
		if err = e.sixCampRecordSnapshot(shared, actor, eventMS); err != nil {
			return err
		}
		unified, er := e.SixCampHasUnifiedMap(shared, actor)
		if er != nil {
			return er
		}
		if unified {
			g := unions.ForRole(actor.ID)
			if er = writePrivate(shared, fmt.Sprintf("six-camp:unified:%d:%d", v.Period, v.Unions[g.ID].Group), camp); er != nil {
				return er
			}
		}
	}
	return nil
}

// 139002 is the native virtual achievement item (type 5), displayed through
// ITEM_COUNT_WITH_TID in battle reports and SixCampBackSettle. Keep this
// producer narrow rather than permitting all virtual items in generic Grant.
func (e *Engine) sixCampGrantScore(actor *storage.Role, n int64) error {
	item := e.Config.Get("Item", 139002)
	if item == nil || item.N("type") != 5 || item.N("effect") != 0 || n < 0 {
		return Deny("invalid six camp achievement")
	}
	for _, field := range []int64{Key(13005, 139002), Key(2005, 139002)} {
		if n > 9007199254740991-Get(actor, field) {
			return Deny("six camp achievement overflow")
		}
	}
	ledger, err := e.sixCampScoreLedger(actor)
	if err != nil {
		return err
	}
	if ledger.Score > 9007199254740991-n {
		return Deny("six camp score overflow")
	}
	ledger.Score += n
	if err = writePrivate(actor, "six-camp:score", ledger); err != nil {
		return err
	}
	actor.Set(Key(13005, 139002), Get(actor, Key(13005, 139002))+n)
	actor.Set(Key(2005, 139002), Get(actor, Key(2005, 139002))+n)
	_, err = e.sixCampHuntState(actor)
	return err
}

func (e *Engine) SixCampProjectTiles(shared, actor *storage.Role, tiles []any) error {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil {
		return nil
	}
	state, err := readPrivate[*SixCampTilesState](shared, fmt.Sprintf("six-camp:tiles:%d:%d", v.Period, v.Unions[g.ID].Group))
	if err != nil || state == nil {
		return err
	}
	for _, cfg := range e.Config.Tables["SixCampTile"] {
		if cfg.N("mapType") != 1 {
			continue
		}
		id := cfg.N("tid")
		canonical, er := e.sixCampCanonicalTile(id)
		if er != nil {
			return er
		}
		if tile := state.Rows[canonical]; tile != nil {
			actor.Set(Key(38147, id), tile.Camp)
		}
	}
	for _, raw := range tiles {
		row := raw.(map[string]any)
		id := gameconfig.Number(row["tileTid"])
		canonical, er := e.sixCampCanonicalTile(id)
		if er != nil {
			return er
		}
		if tile := state.Rows[canonical]; tile != nil {
			row["camp"] = tile.Camp
			row["wallHp"] = tile.WallHP
		}
	}
	return nil
}
func (e *Engine) SixCampBattleQuery(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 {
		return nil, Deny("unknown six camp activity")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil, Deny("six camp map entry required")
	}
	id, err := e.sixCampCanonicalTile(args.N("tileTid"))
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("six-camp:battles:six-camp:tiles:%d:%d", v.Period, v.Unions[g.ID].Group)
	battles, err := readPrivate[*SixCampBattles](shared, key)
	if err != nil {
		return nil, err
	}
	if battles == nil || battles.Rows[id] == nil {
		return nil, Deny("six camp no recorded battle")
	}
	return battles.Rows[id].Frame, nil
}
