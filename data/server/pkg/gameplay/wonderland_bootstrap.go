package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// This complete configuration contract is deliberately not in ActivityMain yet.
// Publication still requires all visible original-client dependencies to close.
func (e *Engine) WonderlandMain(actor *storage.Role) any {
	p, end, show := e.activityPeriod()
	return map[string]any{"activityId": 819, "type": 251, "childType": 1, "serverId": Get(actor, 1061), "groupType": 1, "beginShowTime": p * 1000, "beginTime": (p + 86400) * 1000, "endTime": end * 1000, "settleEndTime": end * 1000, "endShowTime": show * 1000, "name": "仙境探险", "sort": 14, "round": 1}
}
func (e *Engine) WonderlandDetail(actor *storage.Role) (any, error) {
	if Get(actor, Key(2004, 6160)) == 0 || Get(actor, 1061) <= 0 {
		return nil, Deny("wonderland locked")
	}
	values := map[string]string{"EXCHANGE_SCORE_ITEM_ID": "170122", "HSISLAND_ENERGY_CONSUME": "1;1", "HSISLAND_END_TIME_OF_EACH_DAY": "24", "HSISLAND_OPEN_TIME_OF_EACH_DAY": "0", "HSISLAND_WATERS_ISLAND_NUM": "3", "HSISLAND_GO_NEXT_WATERS": "3", "HSISLAND_ATTACK_CD": "1|1", "HSISLAND_NO_ACTIVE_TIME": "0", "HSISLAND_CREATE_TEAM_TIME": "86400", "HSISLAND_MAP_GENERATE_PARAM": "0", "HSISLAND_POWER_PARAM": "0|0", "HSISLAND_DONATE_ITEM_ID": "170123", "HSISLAND_INITIAL_DOUBLE_DONATE_NUM": "3", "HSISLAND_ADD_DOUBLE_DONATE_NUM": "0", "HSISLAND_DONATE_REWARD": "101000=1,1", "HSISLAND_DONATE_ADD_PROGRESS": "100", "HSISLAND_PVE_INITIAL_INVITE_TIMES": "3", "HSISLAND_PVE_INVITE_TIMES_RECOVER": "3", "HSISLAND_PVE_PROTECT_TIME": "0", "HSISLAND_PVE_ENERGY_INCREASE": "0", "HSISLAND_PVE_INITIAL_ASSIST_TIMES": "1", "HSISLAND_PVE_ASSIST_TIMES_RECOVER": "1", "HSISLAND_PVE_LARGE_MONSTER_GENERATE": "0", "HSISLAND_PVP_RANGE": "0|0", "HSISLAND_PVP_FAULT_TOLERANT": "0", "HSISLAND_PVP_BASIS_REWARD": "101000=1,1", "HSISLAND_PVP_BASIS_SCORE": "0", "HSISLAND_PVP_SCORE_PARAM": "0|0|0|0|0|0", "HSISLAND_FOUND_BOX_FREE_TIMES": fmt.Sprint(wonderBoxFinderTimes), "HSISLAND_BOX_TIMES": fmt.Sprint(wonderBoxTimes), "HSISLAND_BOX_CONSUME_ENERGY": fmt.Sprint(wonderBoxEnergy), "HSISLAND_HOLY_PILLARS_BOSS_TIME": "0|0", "HSISLAND_KEY_APPEAR_PARAM": "3|1", "HSISLAND_KEY_GET_SCORE": "0", "HSISLAND_KEY_WEIGHT_INCREASE": "0,0", "HSISLAND_KEY_GUARANTEE_PARAM": "3|1", "HSISLAND_LIGHT_LATTICE_PARAM": "1", "HSISLAND_CHOOSE_SCORE_PARAM": "0|0", "HSISLAND_RELIC_CONSUME": "1;2;3", "HSISLAND_RELIC_SCORE": "0|0|0", "HSISLAND_RELIC_SHOW_REWARD": "", "HSISLAND_PERSON_RECORD_LIMIT": "100", "HSISLAND_GUILD_RECORD_LIMIT": "100", "HSISLAND_DUEL_GUILD_NOTICE": "0", "HSISLAND_FAST_FUNCTION_OPEN_CONSUME": "170124=0", "HSISLAND_FAST_FUNCTION_OPEN_COND": "0", "HSISLAND_FAST_FUNCTION_DOLL_ID": "170124", "HSISLAND_FAST_FUNCTION_LATTICE_PARAM": "0", "HSISLAND_BATCH_EXPLORE_ID": "0", "PREVIEW_REWARD": "101000=1", "EVENT_WEIGHT_SHOW": "3,1|4,1|8,1|9,1|10,1", "HSISLAND_FIGHT_COEFFICIENT_1": "1", "HSISLAND_FIGHT_COEFFICIENT_2": "1", "HSISLAND_FIGHT_COEFFICIENT_3": "1", "HSISLAND_FIGHT_COEFFICIENT_4": "1", "HSISLAND_HOLY_PILLARS_BOSS_NEED_PROGRESS": "0", "HSISLAND_HOLY_PILLARS_NOTICE_TIME": "0", "HSISLAND_HOLY_PILLARS_BOSS_ORDER": "", "MALL_KEEP_TIME": "0", "BOSS_UNION_MEMBER_NUM": "0", "ENERGY_COST_TO_CHALLENGE_COUNT": "0=0"}
	for key, value := range e.WonderlandBossParams() {
		values[key] = value
	}
	keys := []string{}
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	params := []any{}
	for _, key := range keys {
		params = append(params, map[string]any{"param": key, "value": values[key]})
	}
	pves := []any{}
	for id := int64(1); id <= 8; id++ {
		row := e.Config.Get("WonderlandMonster", id)
		if row == nil || row.N("type") == 3 {
			return nil, Deny("wonderland monster configuration unavailable")
		}
		reward := ""
		quality := int64(1)
		if id >= 6 {
			reward = "101000=1,1"
			quality = 6
		}
		pves = append(pves, map[string]any{"id": id, "quality": quality, "score": int64(0), "reward": reward})
	}
	pves = append(pves, map[string]any{"id": e.wonderBossID(), "quality": int64(6), "score": int64(0), "reward": "101000=1,1"})
	// Local relic rewards are published; gift events remain unavailable.
	unique, err := json.Marshal(map[string]any{"pveConfigs": pves, "relicConfigs": wonderRelicConfigs(), "giftConfigs": []any{}})
	if err != nil {
		return nil, err
	}
	fund, err := e.GenericActivityDetail(actor, 819)
	if err != nil {
		return nil, err
	}
	f := fund.(map[string]any)
	fc := f["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	wonderlandFundPresentation(fc)
	p, _, _ := e.activityPeriod()
	return map[string]any{"activityId": 819, "detailConfig": map[string]any{"md5": fmt.Sprintf("wonderland-boss-v2-%d", p), "commonConfig": map[string]any{"mainConfig": e.WonderlandMain(actor), "conditionConfig": fc["conditionConfig"], "mallConfig": fc["mallConfig"], "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": WonderlandRankConfigs()}, "uniqueConfig": string(unique)}, "conditionDataList": f["conditionDataList"], "mallBuyCountList": f["mallBuyCountList"], "playerData": "{}"}, nil
}
