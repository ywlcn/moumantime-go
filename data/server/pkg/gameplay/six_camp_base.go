package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

const SixCampActivityID int64 = 812

type SixCampRegistration struct{ UnionID, Rank, Group, Camp int64 }
type SixCampWorld struct {
	Period       int64
	NextRank     int64
	Unions       map[int64]*SixCampRegistration
	Entered      map[int64]int64
	EnteredUnion map[int64]int64
	LastPing     map[int64]int64
}

func (e *Engine) SixCampMain() any {
	start, _, show := e.activityPeriod()
	return map[string]any{"activityId": SixCampActivityID, "type": 147, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": (start + 6*86400) * 1000, "endShowTime": show * 1000, "settleEndTime": (start + 6*86400) * 1000, "name": "六国争霸", "sort": 20, "round": 1, "matchRank": 1}
}

// Local simulation: weekly real-union registration, stable groups of six and
// three scheduled venues. Static city/tile identity remains the client config.
func (e *Engine) SixCampDetail(r *storage.Role, id int64) (any, error) {
	if id != SixCampActivityID || Get(r, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp activity locked")
	}
	if _, err := e.sixCampFloorProgress(r); err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	periods := []any{}
	for i, h := range []int64{0, 1, 2, 40, 48, 50, 88, 96, 98, 136, 144} {
		next := []int64{1, 2, 40, 48, 50, 88, 96, 98, 136, 144, 168}[i]
		periods = append(periods, map[string]any{"id": i + 1, "beginTime": (start + h*3600) * 1000, "durationTime": next - h, "param": 1000000})
	}
	params := specialParameters("SixCamp")
	sixCampInactiveBuffParameters(params)
	params["SIX_CAMP_TROOPS_UPPER_LIMIT"] = "0=1|2|1|0|1"
	params["SIX_CAMP_QUICK_CLICK"] = "10"
	// Native tip: 100 earned ranked merit unlocks one dispatch; one reserve
	// grants 10 non-ranked merit. Hunting starts at third venue preparation.
	params["SIX_CAMP_BACK_SCORE_RATE"] = "10"
	params["SIX_CAMP_BACK_SCORE_LIMIT_RATE"] = "100"
	params["SIX_CAMP_BACK_SCORE_TIME"] = "3|0"
	paramList := []any{}
	params["SIX_CAMP_WORSHIP_REWARD"] = specialFixedRewardString("Worship")
	keys := []string{}
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		paramList = append(paramList, map[string]any{"param": k, "value": params[k]})
	}
	unique := map[string]any{"sixCampPeriodConfigs": periods, "sixCampMoraleConfigs": []any{map[string]any{"id": 1, "name": "平稳", "min": 0, "max": 100, "powerRate": 1000}}, "sixCampPositionConfigs": []any{map[string]any{"id": 1, "name": "盟主", "content": "统领联盟", "beWorshipReward": specialFixedRewardString("Worship")}, map[string]any{"id": 2, "name": "成员", "content": "联盟成员", "beWorshipReward": specialFixedRewardString("Worship")}}, "sixCampBuffConfigs": []any{}, "sixCampNpcConfigs": []any{}, "sixCampPromoteConfigs": sixCampLocalPromoteConfigs(), "sixCampConscriptionConfigs": []any{}, "sixCampSoldierAddUpConfigs": []any{}}
	unique["sixCampBuffConfigs"] = sixCampBuffConfigs()
	unique["sixCampMoraleConfigs"] = sixCampCatalogRows(sixCampCatalog.Morale)
	unique["sixCampPositionConfigs"] = sixCampCatalogRows(sixCampCatalog.Positions)
	ageConfigs := []any{}
	for _, row := range e.Config.Tables["LeaderAge"] {
		ageConfigs = append(ageConfigs, map[string]any{"id": row.N("tid"), "efficiency": 1})
	}
	unique["sixCampConscriptionConfigs"] = ageConfigs
	soldiers := []any{}
	for _, row := range e.Config.Tables["Soldier"] {
		soldiers = append(soldiers, map[string]any{"id": row.N("tid"), "addUp": 0})
	}
	unique["sixCampSoldierAddUpConfigs"] = soldiers
	npcTypes := map[int64]bool{}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") == 1 {
			npcTypes[row.N("npc_type")] = true
		}
	}
	npcs := []any{}
	for kind := range npcTypes {
		npcs = append(npcs, map[string]any{"id": int64(10000), "type": kind, "force": sixCampLocalTerritoryForce, "wallHpRate": int64(1000), "durableWall": int64(100), "defenderId": strings.TrimSuffix(strings.Repeat("1|2|", 50), "|"), "defenderRate": strings.TrimSuffix(strings.Repeat("1000|", 100), "|")})
	}
	sort.Slice(npcs, func(i, j int) bool {
		return gameconfig.Row(npcs[i].(map[string]any)).N("type") < gameconfig.Row(npcs[j].(map[string]any)).N("type")
	})
	unique["sixCampNpcConfigs"] = npcs
	raw, err := json.Marshal(unique)
	if err != nil {
		return nil, err
	}
	conditions, conditionData, err := e.SixCampAchievementConditions(r)
	if err != nil {
		return nil, err
	}
	mall, counts, shopErr := e.sixCampCatalogShopDetail(r, id)
	if shopErr != nil {
		return nil, shopErr
	}
	return map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": fmt.Sprintf("six-camp-v7-rank-award-%s-%d", specialCatalogVersion+"-"+sixCampCatalogVersion(), start), "commonConfig": map[string]any{"mainConfig": e.SixCampMain(), "conditionConfig": conditions, "mallConfig": mall, "paramConfig": paramList, "lotteryConfig": []any{}, "rankConfig": sixCampVariantRankConfigs(id)}, "uniqueConfig": string(raw)}, "conditionDataList": conditionData, "mallBuyCountList": counts, "playerData": "{}"}, nil
}

func (e *Engine) sixCampPrepare(shared *storage.Role) (*SixCampWorld, *UnionRegistry, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, nil, err
	}
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampWorld](shared, "six-camp:world")
	if err != nil {
		return nil, nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampWorld{Period: start}
	}
	if v.Unions == nil {
		v.Unions = map[int64]*SixCampRegistration{}
	}
	if v.Entered == nil {
		v.Entered = map[int64]int64{}
	}
	if v.EnteredUnion == nil {
		v.EnteredUnion = map[int64]int64{}
	}
	if v.LastPing == nil {
		v.LastPing = map[int64]int64{}
	}
	ids := []int64{}
	for id, g := range u.Guilds {
		if len(g.Members) > 0 && v.Unions[id] == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		v.NextRank++
		v.Unions[id] = &SixCampRegistration{UnionID: id, Rank: v.NextRank, Group: (v.NextRank-1)/6 + 1, Camp: (v.NextRank-1)%6 + 1}
	}
	return v, u, nil
}

func (e *Engine) sixCampTiles(v *SixCampWorld, u *UnionRegistry, group int64) ([]any, []any, error) {
	cityCamp := map[int64]int64{}
	camps := []any{}
	for id, reg := range v.Unions {
		g := u.Guilds[id]
		if reg.Group != group || g == nil || len(g.Members) == 0 {
			continue
		}
		cfg := e.Config.Get("SixCampType", reg.Camp)
		if cfg == nil || cfg.N("mapType") != 1 {
			return nil, nil, Deny("six camp static camp missing")
		}
		cityCamp[cfg.N("city")] = reg.Camp
		camps = append(camps, map[string]any{"type": reg.Camp, "unionId": id, "unionName": g.Name, "name": g.Name, "flag": g.Flag, "leaderId": g.Leader, "score": 0})
	}
	tiles := []any{}
	for _, row := range e.Config.Tables["SixCampTile"] {
		if row.N("mapType") == 1 {
			tiles = append(tiles, map[string]any{"tileTid": row.N("tid"), "camp": cityCamp[row.N("city")]})
		}
	}
	if len(tiles) == 0 {
		return nil, nil, Deny("six camp map config missing")
	}
	sort.Slice(camps, func(i, j int) bool {
		return gameconfig.Row(camps[i].(map[string]any)).N("type") < gameconfig.Row(camps[j].(map[string]any)).N("type")
	})
	return tiles, camps, nil
}

func (e *Engine) SixCampBase(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp activity locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	var reg *SixCampRegistration
	if guild != nil {
		reg = v.Unions[guild.ID]
	}
	save := func(out any) (any, error) {
		if er := writePrivate(shared, "six-camp:world", v); er != nil {
			return nil, er
		}
		if er := e.SixCampFloorProject(shared, actor); er != nil {
			return nil, er
		}
		if er := e.SixCampCommandProject(shared, actor); er != nil {
			return nil, er
		}
		if op == "enter" {
			if er := e.SixCampHomeInitialize(shared, actor); er != nil {
				return nil, er
			}
		}
		return out, nil
	}
	groups := map[int64]bool{}
	for id, r := range v.Unions {
		if g := u.Guilds[id]; g != nil && len(g.Members) > 0 {
			groups[r.Group] = true
		}
	}
	floorGroups := []any{}
	if len(groups) > 0 {
		floorGroups = append(floorGroups, map[string]any{"floorId": int64(10000), "groupCount": len(groups)})
	}
	if op == "playerBaseData" {
		out := map[string]any{"floorGroupList": floorGroups, "unionPosition": int64(0), "floor": int64(0), "group": int64(0), "qualificationType": int64(0), "promotionLimit": int64(0), "selfRank": int64(0), "unionId": int64(0), "hero": int64(0), "lastFloor": int64(0), "lastGroup": int64(0), "openHigh": false, "bloc": int64(0)}
		if reg != nil {
			_, hero, er := e.sixCampVoteData(shared, actor, guild, 0)
			if er != nil {
				return nil, er
			}
			out["hero"] = hero
			out["floor"] = int64(10000)
			out["group"] = reg.Group
			out["camp"] = reg.Camp
			out["selfRank"] = reg.Rank
			out["unionId"] = guild.ID
			out["unionPosition"] = int64(2)
			if guild.Leader == actor.ID {
				out["unionPosition"] = int64(1)
			}
		}
		if er := e.SixCampSettlementProject(shared, actor, out); er != nil {
			return nil, er
		}
		return save(out)
	}
	if reg == nil {
		return nil, Deny("six camp real union membership required")
	}
	floor, group := args.N("floorId"), args.N("groupId")
	if floor != 10000 || !groups[group] {
		return nil, Deny("six camp unknown group")
	}
	if op == "getGroupList" {
		metrics, er := e.SixCampGroupMetrics(shared, group)
		if er != nil {
			return nil, er
		}
		list := []any{}
		for id, r := range v.Unions {
			g := u.Guilds[id]
			if r.Group != group || g == nil || len(g.Members) == 0 {
				continue
			}
			list = append(list, map[string]any{"unionId": id, "unionName": g.Name, "flag": g.Flag, "serverId": e.UnionServerID(g), "masterName": "", "memberNum": len(g.Members), "rank": metrics[id].Rank, "camp": r.Camp, "bloc": int64(0), "memberScore": int64(0), "cityScore": metrics[id].Force})
		}
		sort.Slice(list, func(i, j int) bool {
			return gameconfig.Row(list[i].(map[string]any)).N("rank") < gameconfig.Row(list[j].(map[string]any)).N("rank")
		})
		return save(map[string]any{"floorId": floor, "groupId": group, "groupInfoList": list, "winBloc": int64(0)})
	}
	if group != reg.Group {
		return nil, Deny("six camp group ownership mismatch")
	}
	if op == "ping" {
		if v.Entered[actor.ID] != group || v.EnteredUnion[actor.ID] != guild.ID {
			return nil, Deny("six camp map not entered")
		}
		if err := e.SixCampMilitarySync(actor); err != nil {
			return nil, err
		}
		v.LastPing[actor.ID] = e.Sec()
		if err := e.SixCampMarchSync(shared, actor); err != nil {
			return nil, err
		}
		return save(nil)
	}
	if op != "enter" {
		return nil, Deny("unsupported six camp base operation")
	}
	tiles, camps, err := e.sixCampTiles(v, u, group)
	if err != nil {
		return nil, err
	}
	actor.Set(26147, reg.Camp)
	actor.Set(15147, Get(actor, 5001))
	actor.Set(30147, 1)
	actor.Set(27147, guild.Leader)
	if err := e.SixCampRepairSoldierHomes(actor); err != nil {
		return nil, err
	}
	if _, ok := actor.Attributes["17147"]; !ok {
		actor.Set(17147, 0)
	}
	if _, ok := actor.Attributes["18147"]; !ok {
		actor.Set(18147, e.Sec())
	}
	v.Entered[actor.ID] = group
	if v.EnteredUnion[actor.ID] != guild.ID {
		actor.Set(35147, false)
		actor.Set(48147, false)
		for _, row := range e.Config.Tables["SoldierType"] {
			actor.Set(Key(31147, row.N("tid")), false)
			actor.Set(Key(32147, row.N("tid")), false)
		}
	}
	v.EnteredUnion[actor.ID] = guild.ID
	v.LastPing[actor.ID] = e.Sec()
	states := []any{}
	if err = e.SixCampProjectTiles(shared, actor, tiles); err != nil {
		return nil, err
	}
	for _, raw := range tiles {
		tile := raw.(map[string]any)
		id := tile["tileTid"].(int64)
		actor.Set(Key(38147, id), tile["camp"])
		states = append(states, map[string]any{"tileTid": id, "inFight": false})
	}
	if err := e.SixCampMarchSync(shared, actor); err != nil {
		return nil, err
	}
	all, mine, err := e.SixCampMapTeams(shared, actor)
	if err != nil {
		return nil, err
	}
	first, err := e.SixCampFirstSync(actor)
	if err != nil {
		return nil, err
	}
	unified, err := e.SixCampHasUnifiedMap(shared, actor)
	if err != nil {
		return nil, err
	}
	return save(map[string]any{"teamPathList": all, "tileInfoList": tiles, "myTeamList": mine, "tileStateList": states, "campInfoList": camps, "fightStartTime": (v.Period + 2*3600) * 1000, "backHome": unified, "firstSync": first, "flyGeneralInfoList": []any{}, "floorId": floor, "groupId": group})
}
