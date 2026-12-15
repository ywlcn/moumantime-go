package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// Display acknowledgements carry no rewards, battle authority or settlement state.
func (e *Engine) SkyBattleDisplayAck(r *storage.Role, id, value int64) error {
	if !e.SkyBattlePublished(r) && !(r != nil && Get(r, Key(2004, 8029)) > 0 && id == Key(9329, 805) && value == 5) {
		return Deny("sky battle display unavailable")
	}
	switch id % 100000 {
	case 4329:
		if id != Key(4329, 805) || value != 1 {
			return Deny("invalid sky entrance acknowledgement")
		}
		r.Set(id, true)
	case 10329:
		if id != 10329 || value != 1 {
			return Deny("invalid sky rule acknowledgement")
		}
		r.Set(id, true)
	case 5329:
		if id != 5329 || value < e.Sec()-300 || value > e.Sec()+300 {
			return Deny("invalid sky shop acknowledgement")
		}
		r.Set(id, e.Sec())
	case 9329:
		if id == Key(9329, 805) && value == 5 {
			p, _, _ := e.activityPeriod()
			receipt, err := readPrivate[*SkyBattleScoreReceipt](r, skyBattleFinalReceiptKey)
			if err != nil {
				return err
			}
			if receipt == nil || receipt.Period != p || !e.skyBattleFinalFinished() {
				return Deny("final settlement acknowledgement unavailable")
			}
			r.Set(id, value)
			return nil
		}
		p, _, _ := e.activityPeriod()
		receipt, err := readPrivate[*SkyBattleScoreReceipt](r, skyBattleScoreReceiptKey)
		if err != nil {
			return err
		}
		if id != Key(9329, 805) || value != 3 || !e.skyBattlePointsFinished() || receipt == nil || receipt.Period != p {
			return Deny("invalid sky promotion acknowledgement")
		}
		r.Set(id, value)
	default:
		return Deny("unsupported sky display acknowledgement")
	}
	return nil
}

// Publish the implemented weekly stages through the final result display.
func (e *Engine) SkyBattlePublished(r *storage.Role) bool {
	if !e.rotationAllows(SkyBattleActivityID) {
		return false
	}
	start, _, _ := e.activityPeriod()
	return r != nil && Get(r, Key(2004, 8029)) > 0 && Get(r, 1061) > 0 && e.Sec() >= start && e.Sec() < start+7*86400
}
func (e *Engine) SkyBattleMain() any {
	start, _, _ := e.activityPeriod()
	return map[string]any{"activityId": SkyBattleActivityID, "type": 276, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": (start + 5*86400) * 1000, "endShowTime": (start + 7*86400) * 1000, "settleEndTime": (start + 7*86400) * 1000, "name": "九霄之战", "sort": 10, "round": 1}
}
func (e *Engine) skyBattlePublicStage() map[string]any {
	start, _, _ := e.activityPeriod()
	stage := e.skyBattleSchedule()
	begin, end, typ := start, start+86400, int64(1)
	switch stage {
	case 2:
		begin, end = start+86400, start+2*86400
	case 3:
		begin, end, typ = start+2*86400, start+4*86400, 2
	case 4:
		begin, end = start+4*86400, start+4*86400+3600
		if e.Sec() >= end {
			begin, end, typ = start+4*86400+3600, start+5*86400, 2
		}
	case 5:
		begin, end = start+5*86400, start+7*86400
	}
	id := stage
	if stage == 4 && typ == 2 {
		id = 5
	}
	if stage == 5 {
		id = 6
	}
	return map[string]any{"timeId": id, "timeType": typ, "schedule": stage, "round": int64(1), "beginMs": begin * 1000, "endMs": end * 1000}
}
func (e *Engine) SkyBattleDetail(r *storage.Role) (any, error) {
	if !e.SkyBattlePublished(r) {
		return nil, Deny("sky battle publication window closed or locked")
	}
	start, _, _ := e.activityPeriod()
	times := []any{}
	for _, v := range [][6]int64{{1, 1, 1, 1, 0, 1440}, {2, 1, 2, 2, 0, 1440}, {3, 2, 3, 3, 0, 2880}, {4, 1, 4, 5, 0, 60}, {5, 2, 4, 5, 60, 1380}, {6, 1, 5, 6, 0, 2880}} {
		times = append(times, map[string]any{"timeId": v[0], "type": v[1], "schedule": v[2], "round": 1, "beginDay": v[3], "beginTime": v[4], "durTime": v[5]})
	}

	contests := []any{}
	for typ := 1; typ <= 2; typ++ {
		for floor := 3; floor >= 1; floor-- {
			contests = append(contests, map[string]any{"type": typ, "round": 1, "floor": floor, "winCount": 2, "failCount": 2, "reward": "", "tipCount": 0})
		}
	}
	unique, err := json.Marshal(map[string]any{"t_s_activity_skybattle_match": []any{map[string]any{"id": 1, "name": "九霄战区", "minLevel": 0, "maxLevel": 999999}}, "t_s_activity_skybattle_time": times, "t_s_activity_skybattle_contest": contests, "t_s_activity_skybattle_tier": skyBattlePointTiers()})
	if err != nil {
		return nil, err
	}
	params := specialParameters("SkyBattle")
	params["SKY_BATTLE_WORSHIP"] = specialFixedRewardString("Worship")
	keys := []string{}
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := []any{}
	for _, k := range keys {
		rows = append(rows, map[string]any{"param": k, "value": params[k]})
	}
	mall, counts, err := e.skyBattleShopDetail(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"activityId": SkyBattleActivityID, "detailConfig": map[string]any{"md5": fmt.Sprintf("sky-public-rank-v4-%s-%d", specialCatalogVersion, start), "commonConfig": map[string]any{"mainConfig": e.SkyBattleMain(), "conditionConfig": skyBattleGuessConditions(), "mallConfig": mall, "paramConfig": rows, "lotteryConfig": []any{}, "rankConfig": skyBattleRankConfigs()}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": counts, "playerData": "{}"}, nil
}

func skyBattleGuessConditions() []any {
	rows := []any{}
	for tier := 1; tier <= 3; tier++ {
		rows = append(rows, map[string]any{"activityId": 805, "conditionId": 6200 + tier, "type": 620, "title": "前三名竞猜", "desc": fmt.Sprintf("猜中%d个对应名次", tier), "param": []string{fmt.Sprint(tier)}, "rewards": specialFixedRewardString(fmt.Sprintf("Guess%d", tier)), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
	}
	return rows
}
