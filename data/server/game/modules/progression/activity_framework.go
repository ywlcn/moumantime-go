package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerActivityFramework(reg *message.Registry) {
	for _, op := range []string{"getGroupInfo", "buyMall", "adBuy", "optionalGiftSelect", "optionalGiftBatchSelect", "setConditionOptionRewards", "batchSetConditionOptionRewards", "battleFundConditionOptionReward", "batchBattleFundConditionOptionReward", "getBattlePassRewards", "getRankReward", "getCommonRankReward", "getUnionRankInfo", "joinUnionInfo", "upvote", "syncFormation", "getFundsAward", "triggerGift", "setReplaceIndex", "clienttrigger", "getUnionRechargeNameList", "getUnionRechargeRewardNameList"} {
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if obj, ok := q.Data.(map[string]any); ok && (op == "getBattlePassRewards" || op == "getFundsAward") {
				if id, valid := message.Integer(obj["activityId"]); valid && id == 818 {
					return m.expandedActivityTasks(s, q, op)
				}
				if id, valid := message.Integer(obj["activityId"]); valid && id == 867 {
					return m.teamWestLandTaskRequest(s, q, op)
				}
			}
			if op == "getRankReward" || op == "getCommonRankReward" {
				if joyLifeRankRewardRequest(q.Data) {
					return m.joyLifeRankRequest(s, q, unionAccount, op)
				}
				if chaosRankRewardRequest(q.Data) {
					return m.chaosRankReward(s, q, op)
				}
				if budoRankRewardRequest(q.Data) {
					return m.budoActivityRank(s, q, op)
				}
			}
			if op == "buyMall" && sixCampCatalogRequestID(q) != 0 {
				return m.sixCampCatalogRequest(unionAccount, s, q, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && (sixCampVariantRequestID(q) != 0 || sixCampCatalogRequestID(q) == gameplay.SixCampActivityID) {
				return m.sixCampCatalogRequest(unionAccount, s, q, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward" || op == "getUnionRankInfo") && evergrandeRankRequest(q.Data) {
				return m.evergrandeRank(s, q, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward" || op == "getUnionRankInfo") && explorationRankRequest(q.Data) {
				return m.explorationRank(s, q, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && fourSeaRankRequest(q.Data) {
				return m.fourSeaRankReward(s, q)
			}
			if op == "buyMall" {
				if obj, err := message.Object(q.Data); err == nil {
					id, _ := message.Integer(obj["activityId"])
					mid, _ := message.Integer(obj["mallId"])
					if id == 818 {
						return m.expandedActivityTasks(s, q, op)
					}
					if id == 841 && gameplay.IsRocketCompletionShopOffer(mid) {
						return m.buyRocketCompletionShop(s, q, obj)
					}
					if id, ok := message.Integer(obj["activityId"]); ok && id == gameplay.FiveHillActivityID {
						return m.fiveHillLocalRequest(s, q, "buyMall")
					}
				}
			}
			if op == "getGroupInfo" && wonderlandActivityGroupRequest(q.Data) {
				return m.wonderlandActivityGroup(s, q, unionAccount)
			}
			if op == "getGroupInfo" && chaosActivityGroupRequest(q.Data) {
				return m.chaosActivityGroup(s, q, unionAccount)
			}
			if op == "getUnionRechargeNameList" {
				obj, er := message.Object(q.Data)
				if er == nil {
					if id, ok := message.Integer(obj["activityId"]); ok && id == 819 {
						if _, er := egyptRequest(q, "activityId"); er != nil {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland union help request")}, nil
						}
						return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.WonderlandUnionHelp(r) })
					}
					if id, ok := message.Integer(obj["activityId"]); ok && id == 815 {
						return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SixCampPeakUnionHelp(r) })
					}
					if id, ok := message.Integer(obj["activityId"]); ok && id == 818 {
						return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
							return m.Context.Engine.ChaosJourneyUnionHelp(r)
						})
					}
				}
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && wonderlandRankRewardRequest(q.Data) {
				return m.wonderlandRankReward(s, q, unionAccount, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && skyRepairBattleRankRequest(q.Data) {
				return m.skyRepairRankReward(s, q, unionAccount, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && civilBattleRankRequest(q.Data) {
				return m.civilizationRankReward(s, q, unionAccount, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && sixCampPeakActivityGroupRequest(q.Data) {
				return m.sixCampPeakKingReward(s, q, unionAccount, op)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && skyBattleRankRequest(q.Data) {
				return m.skyBattleRanking(s, q, unionAccount, op)
			}
			if op == "getGroupInfo" && sixCampPeakActivityGroupRequest(q.Data) {
				return m.sixCampPeakActivityGroup(s, q, unionAccount)
			}
			if op == "getGroupInfo" && joyLifeActivityGroupRequest(q.Data) {
				return m.joyLifeActivityGroup(s, q, unionAccount)
			}
			if op == "getGroupInfo" && sixCampActivityGroupRequest(q.Data) {
				return m.sixCampActivityGroup(s, q, unionAccount)
			}
			if op == "getGroupInfo" && yanFireActivityGroupRequest(q.Data) {
				return m.yanFireActivityGroup(s, q, unionAccount)
			}
			if (op == "getRankReward" || op == "getCommonRankReward") && yanFireActivityGroupRequest(q.Data) {
				return m.yanFireRanking(s, q, unionAccount)
			}
			query := op == "getGroupInfo" || op == "getRankReward" || op == "getCommonRankReward" || op == "getUnionRankInfo" || op == "joinUnionInfo" || op == "upvote" || op == "getUnionRechargeNameList" || op == "getUnionRechargeRewardNameList"
			var roles []*storage.Role
			var err error
			if query {
				roles, err = m.activityRankingParticipants(s, q.Data)
				if err != nil {
					return message.Result{}, err
				}
			}
			var detail any
			// Newly supplied catalogs use the existing bounded request ledger,
			// so retrying a purchase cannot debit a second time before its limit.
			catalogReceipt := false
			if obj, valid := q.Data.(map[string]any); valid {
				id, _ := message.Integer(obj["activityId"])
				mid, _ := message.Integer(obj["mallId"])
				switch id {
				case 809, 813, 814, 816, 817, 818, 831, 847, 851, 865, 867:
					catalogReceipt = op == "buyMall" && mid >= 40001 && mid <= 40999
				}
				if id == 868 {
					catalogReceipt = (op == "buyMall" && (mid == 41001 || mid == 41002)) || op == "getBattlePassRewards" || op == "getFundsAward"
				}
				if m.Context.Engine.IsHorseTaskActivity(id) {
					catalogReceipt = op == "buyMall" || op == "getBattlePassRewards" || op == "getFundsAward"
				}
			}
			var nonce string
			if catalogReceipt {
				var stale bool
				nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
				if err != nil {
					return message.Result{}, err
				}
				if stale {
					return message.Result{Response: proto.Refuse(q.Sequence, "stale activity catalog request")}, nil
				}
			}
			res, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, er := message.Object(q.Data)
				if er != nil && op == "getGroupInfo" {
					if id, ok := message.Integer(q.Data); ok {
						obj = map[string]any{"activityId": id}
						er = nil
					}
				}
				if er != nil {
					return nil, gameplay.Deny("invalid activity request")
				}
				field := "activityId"
				if op == "syncFormation" {
					field = "activity"
				}
				id, ok := message.Integer(obj[field])
				if !ok || id <= 0 {
					return nil, gameplay.Deny("invalid activity ID")
				}
				if id == gameplay.SixCampActivityID && op == "getUnionRechargeNameList" {
					return m.Context.Engine.SixCampUnionHelp(r)
				}
				var out any
				if query {
					out, er = m.Context.Engine.GenericActivityQuery(r, roles, id, op, obj)
				} else if catalogReceipt {
					out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "activity."+op, obj, func(actor *storage.Role) (any, error) {
						return m.Context.Engine.GenericActivityCommand(actor, id, op, obj)
					})
				} else {
					out, er = m.Context.Engine.GenericActivityCommand(r, id, op, obj)
				}
				if er != nil {
					return nil, er
				}
				// Native activity initialization queries these lists. Sending a
				// full detail back here reinitializes the activity and repeats
				// the query indefinitely (notably YanFire's background bootstrap).
				if op == "getUnionRechargeNameList" || op == "getUnionRechargeRewardNameList" {
					return out, nil
				}
				// Use the same dispatcher as initial detail loading: standalone
				// JoyLife and weekly horse activities have no generic definition.
				detail, er = m.Context.Engine.ActivityDetail(r, id)
				return out, er
			})
			if err == nil && res.Response.Code == nil && detail != nil {
				res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}})
				res.Pushes = appendActivityPlayerData(res.Pushes, detail)
			}
			return res, err
		})
	}
}

// Detail refreshes rebuild configuration, whereas 1009 calls the original
// activity's onRoleDataChanged and updates its live progress model.
func appendActivityPlayerData(pushes []proto.Push, detail any) []proto.Push {
	pushes = appendTreasureHuntingDetail(pushes, detail)
	if data, ok := detail.(map[string]any); ok {
		id, _ := message.Integer(data["activityId"])
		if id != gameplay.FreeWeekCardActivityID {
			return pushes
		}
		if player, ok := data["playerData"].(string); ok && player != "" && player != "null" {
			pushes = append(pushes, proto.Push{Sequence: -3, OpCode: 1009, Data: map[string]any{"activityId": data["activityId"], "playerData": player}})
		}
	}
	return pushes
}

func appendTreasureHuntingDetail(pushes []proto.Push, detail any) []proto.Push {
	if data, ok := detail.(map[string]any); ok {
		id, _ := message.Integer(data["activityId"])
		if id == gameplay.TreasureHuntingActivityID {
			if raw, ok := data["playerData"].(string); ok {
				var state map[string]any
				if json.Unmarshal([]byte(raw), &state) == nil {
					pushes = append(pushes, proto.Push{Sequence: -3, OpCode: 2080001, Data: state})
				}
			}
		}
	}
	return pushes
}
