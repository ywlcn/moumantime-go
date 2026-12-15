package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const InviteActivityID int64 = 300001

func (e *Engine) inviteMain() any {
	return map[string]any{"activityId": InviteActivityID, "type": 156, "childType": 1, "serverId": e.ServerID(), "beginShowTime": 1577836800000, "beginTime": 1577836800000, "endTime": 4102444800000, "endShowTime": 4102444800000, "settleEndTime": 4102444800000, "name": "好友邀请", "sort": 4}
}
func inviteConditions(r *storage.Role) ([]any, []any) {
	configs, data := []any{}, []any{}
	for _, tier := range invitationTiers {
		id := tier.ID
		configs = append(configs, map[string]any{"activityId": InviteActivityID, "conditionId": id, "type": 156, "title": "邀请好友", "desc": "累计邀请 {1} 个不同账号", "param": []string{"0", fmt.Sprint(tier.Threshold)}, "rewards": invitationRewardString(tier.Rewards), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
		data = append(data, map[string]any{"conditionId": id, "value": fmt.Sprint(state(r)["invite:count"]), "getReward": state(r)[fmt.Sprintf("invite:claimed:%d", id)] != 0, "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
	}
	return configs, data
}
func (e *Engine) inviteDetail(r *storage.Role) any {
	configs, data := inviteConditions(r)
	total := int64(0)
	for _, tier := range invitationTiers {
		for _, p := range tier.Rewards {
			if p.Item == 101000 {
				total += p.Count
			}
		}
	}
	detail := map[string]any{"activityId": InviteActivityID, "detailConfig": map[string]any{"commonConfig": map[string]any{"mainConfig": e.inviteMain(), "conditionConfig": configs, "mallConfig": []any{}, "paramConfig": []any{map[string]any{"param": "showReward", "value": fmt.Sprintf("101000=%d", total)}}, "lotteryConfig": []any{}, "rankConfig": []any{}}, "uniqueConfig": "{}"}, "conditionDataList": data, "mallBuyCountList": []any{}, "playerData": "{}"}
	if err := stampActivityConfig(detail); err != nil {
		panic(err)
	}
	return detail
}
func (e *Engine) inviteClaim(r *storage.Role, ids []int64) (*Award, error) {
	if Get(r, Key(2004, 1005)) == 0 {
		return nil, Deny("invitation activity locked")
	}
	if len(ids) == 0 || len(ids) > len(invitationTiers) {
		return nil, Deny("invalid invitation rewards")
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		key := fmt.Sprintf("invite:claimed:%d", id)
		if id < 1 || id > int64(len(invitationTiers)) || seen[id] || state(r)["invite:count"] < invitationTiers[id-1].Threshold || state(r)[key] != 0 {
			return nil, Deny("invitation reward unavailable")
		}
		seen[id] = true
	}
	a := NewAward()
	for _, id := range ids {
		for _, p := range invitationTiers[id-1].Rewards {
			if err := e.Grant(r, a, p.Item, p.Count); err != nil {
				return nil, err
			}
		}
		state(r)[fmt.Sprintf("invite:claimed:%d", id)] = 1
	}
	return a, nil
}
