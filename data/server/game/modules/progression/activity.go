package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerActivities(reg *message.Registry) {
	m.registerActivityFramework(reg)
	for op, id := range map[string]int64{"onAdView2": gameplay.FreeAdWatchID, "onTriggerAdView": gameplay.FreeAdGiftID} {
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return map[string]any{}, m.Context.Engine.FreeAdAdvance(r, id)
			})
		})
	}
	for _, op := range []string{"onAdView", "getEveryDayAdReward", "trigger"} {
		op := op
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if op == "onAdView" {
					return map[string]any{}, e.AdViewed(r)
				}
				if op == "getEveryDayAdReward" {
					return e.EveryDayAdReward(r)
				}
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid activity trigger")
				}
				id, ok := message.Integer(obj["activityId"])
				if !ok {
					return nil, gameplay.Deny("invalid activity ID")
				}
				if _, err = e.ActivityDetail(r, id); err != nil {
					return nil, err
				}
				if gameplay.Get(r, gameplay.Key(1063, id)) == 0 {
					r.Set(gameplay.Key(1063, id), e.Sec())
				}
				return map[string]any{}, nil
			})
		})
	}
	for _, op := range []string{"getRank", "rankState"} {
		op := op
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if joyLifeRankRewardRequest(q.Data) {
				return m.joyLifeRankRequest(s, q, unionAccount, op)
			}
			if op == "rankState" && chaosRankRewardRequest(q.Data) {
				return m.chaosRankReward(s, q, op)
			}
			if budoRankRewardRequest(q.Data) {
				return m.budoActivityRank(s, q, op)
			}
			if sixCampVariantRequestID(q) != 0 || sixCampCatalogRequestID(q) == gameplay.SixCampActivityID {
				return m.sixCampCatalogRequest(unionAccount, s, q, op)
			}
			if evergrandeRankRequest(q.Data) {
				return m.evergrandeRank(s, q, op)
			}
			if explorationRankRequest(q.Data) {
				return m.explorationRank(s, q, op)
			}
			if op == "rankState" && wonderlandRankRewardRequest(q.Data) {
				return m.wonderlandRankReward(s, q, unionAccount, op)
			}
			if op == "rankState" && fourSeaRankRequest(q.Data) {
				return m.fourSeaRankReward(s, q)
			}
			if op == "rankState" && skyRepairBattleRankRequest(q.Data) {
				return m.skyRepairRankReward(s, q, unionAccount, op)
			}
			if skyRepairBattleRankRequest(q.Data) {
				return m.skyRepairBattleRank(s, q, unionAccount, op)
			}
			if civilBattleRankRequest(q.Data) {
				if op == "rankState" {
					return m.civilizationRankReward(s, q, unionAccount, op)
				}
				return m.civilBattleRank(s, q, unionAccount, op)
			}
			if op == "rankState" && sixCampPeakActivityGroupRequest(q.Data) {
				return m.sixCampPeakKingReward(s, q, unionAccount, op)
			}
			if skyBattleRankRequest(q.Data) {
				return m.skyBattleRanking(s, q, unionAccount, op)
			}
			if yanFireActivityGroupRequest(q.Data) {
				return m.yanFireRanking(s, q, unionAccount)
			}
			roles, err := m.activityRankingParticipantsMode(s, q.Data, true)
			if err != nil {
				return message.Result{}, err
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid activity rank")
				}
				id, ok := message.Integer(obj["activityId"])
				if !ok {
					return nil, gameplay.Deny("invalid activity ID")
				}
				field := "rankTid"
				if op == "rankState" {
					field = "rankType"
				}
				tid, ok := message.Integer(obj[field])
				if !ok {
					return nil, gameplay.Deny("invalid activity rank type")
				}
				if gameplay.GenericActivityKnown(id) {
					return m.Context.Engine.GenericActivityQuery(r, roles, id, op, obj)
				}
				if id == gameplay.PetFightActivityID {
					return m.Context.Engine.PetFightRank(r, roles, id, tid, op == "rankState")
				}
				if tid == 2661 {
					day := ((m.Context.Engine.Sec()+28800)/86400+3)%7 + 1
					rank, err := m.Context.Engine.Great(r, "getRank", id, day)
					if err != nil || op == "getRank" {
						return rank, err
					}
					return map[string]any{"myRank": rank.(map[string]any)["myRank"], "reward": false}, nil
				}
				if _, err := m.Context.Engine.HorseActivityRank(r, id, tid, false); err != nil {
					return nil, err
				}
				rank, err := m.Context.Engine.RoleRank(r, roles, tid, 100)
				if err != nil {
					return nil, err
				}
				if op == "rankState" {
					return map[string]any{"myRank": rank.MyRank, "reward": true}, nil
				}
				return rank, nil
			})
		})
	}
	for _, op := range []string{"detail", "detailList", "getAllActivityByType", "getConditionRewards"} {
		op := op
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if expandedActivityTaskRequest(q, op) {
				return m.expandedActivityTasks(s, q, op)
			}
			if obj, ok := q.Data.(map[string]any); ok && op == "getConditionRewards" {
				if id, valid := message.Integer(obj["activityId"]); valid && id == 867 {
					return m.teamWestLandTaskRequest(s, q, op)
				}
			}
			if op == "getConditionRewards" && sixCampVariantRequestID(q) != 0 {
				return m.sixCampCatalogRequest(unionAccount, s, q, op)
			}
			var details []any
			var rechargeScope gameplay.ActivityRechargeScope
			var rechargeCount int64
			if op == "getConditionRewards" {
				// Only 802 derives a claim condition from other players' recharge.
				// Other activity claims depend entirely on the actor's own ledger.
				obj, _ := message.Object(q.Data)
				if id, _ := message.Integer(obj["activityId"]); id == 802 {
					rows, err := m.Context.Store.RolesByAccount([]string{s.Account})
					if err != nil {
						return message.Result{}, err
					}
					actor := rows[s.Account]
					if actor == nil || actor.ID != s.RoleID {
						return message.Result{Response: proto.Refuse(q.Sequence, "activity role unavailable")}, nil
					}
					rechargeScope, err = m.Context.Engine.ActivityRechargeScope(actor)
					if err != nil {
						return message.Result{}, err
					}
					rechargeCount, err = m.Context.Store.ActivityRechargeCount(rechargeScope.Server, rechargeScope.Period, rechargeScope.Union, s.RoleID)
					if err != nil {
						return message.Result{}, err
					}
				}
			}
			invites, err := m.Context.Store.InvitationCount(s.Account)
			if err != nil {
				return message.Result{}, err
			}
			res, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.State == nil {
					r.State = map[string]int64{}
				}
				r.State["invite:count"] = max(r.State["invite:count"], invites)
				e := m.Context.Engine
				if op == "detailList" {
					list, ok := q.Data.([]any)
					// MActivity requests every published instance in one login batch.
					// Keep it bounded without rejecting the server's own activity list.
					if !ok || len(list) > 256 {
						return nil, gameplay.Deny("invalid activity list")
					}
					seen := map[int64]bool{}
					for _, v := range list {
						obj, er := message.Object(v)
						if er != nil {
							return nil, gameplay.Deny("invalid activity")
						}
						id, ok := message.Integer(obj["activityId"])
						if !ok || id <= 0 || seen[id] {
							return nil, gameplay.Deny("invalid activity ID")
						}
						seen[id] = true
						d, er := e.ActivityDetail(r, id)
						if er != nil {
							return nil, er
						}
						md5, _ := obj["md5"].(string)
						details = append(details, slimActivityDetail(d, md5))
					}
					return map[string]any{}, nil
				}
				obj, er := message.Object(q.Data)
				if er != nil {
					return nil, gameplay.Deny("invalid activity request")
				}
				if op == "getAllActivityByType" {
					typ, ok := message.Integer(obj["actType"])
					if !ok {
						return nil, gameplay.Deny("invalid activity type")
					}
					ids := []any{}
					for _, raw := range e.ActivityMain(r) {
						v := raw.(map[string]any)
						if v["type"] == int(typ) {
							ids = append(ids, v["activityId"])
						}
					}
					return map[string]any{"activityIds": ids}, nil
				}
				id, ok := message.Integer(obj["activityId"])
				if !ok {
					return nil, gameplay.Deny("invalid activity ID")
				}
				if op == "detail" {
					d, er := e.ActivityDetail(r, id)
					if er == nil {
						md5, _ := obj["md5"].(string)
						d = slimActivityDetail(d, md5)
					}
					if er == nil && id == gameplay.TreasureHuntingActivityID {
						details = append(details, d)
					}
					return map[string]any{"activity": d}, er
				}
				ids, er := integers(obj["idList"])
				if er != nil {
					return nil, er
				}
				if id == 802 {
					if er = e.ApplyActivityRechargeCount(r, rechargeScope, rechargeCount); er != nil {
						return nil, er
					}
				} else if gameplay.GenericActivityKnown(id) {
					if _, er = e.GenericActivityQuery(r, nil, id, "getGroupInfo", map[string]any{}); er != nil {
						return nil, er
					}
				}
				a, er := e.ActivityClaim(r, id, ids)
				return a, er
			})
			if err == nil && res.Response.Code == nil && len(details) > 0 {
				// detailList already carries each activity's condition progress.
				// Opcode 1007 would send that same list a second time.
				if op == "detailList" {
					kept := make([]proto.Push, 0, len(res.Pushes))
					for _, push := range res.Pushes {
						if push.OpCode != 1007 {
							kept = append(kept, push)
						}
					}
					res.Pushes = kept
				}
				// One frame with every activity freezes the client. A few per
				// message lets the home screen paint between them.
				if op == "detailList" && len(details) > 4 {
					for start := 0; start < len(details); start += 4 {
						end := start + 4
						if end > len(details) {
							end = len(details)
						}
						res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": details[start:end]}})
					}
				} else {
					res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": details}})
				}
				for _, detail := range details {
					res.Pushes = appendTreasureHuntingDetail(res.Pushes, detail)
				}
			}
			return res, err
		})
	}
	for _, op := range []string{"enter", "resetRank", "getRank"} {
		op := op
		reg.Register("greatNation", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				var id, day int64
				if op != "resetRank" {
					obj, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid great nation request")
					}
					field := "id"
					if op == "getRank" {
						field = "activityId"
					}
					var ok bool
					id, ok = message.Integer(obj[field])
					if !ok {
						return nil, gameplay.Deny("invalid activity ID")
					}
					if op == "getRank" {
						day, ok = message.Integer(obj["weekDay"])
						if !ok {
							return nil, gameplay.Deny("invalid activity day")
						}
					}
				}
				return m.Context.Engine.Great(r, op, id, day)
			})
		})
	}
}

// The client stores detailConfig locally and sends its md5 on the next login.
// A match means the static tables have not changed, so only progress is sent.
func slimActivityDetail(detail any, clientMD5 string) any {
	if clientMD5 == "" {
		return detail
	}
	row, ok := detail.(map[string]any)
	if !ok {
		return detail
	}
	cfg, ok := row["detailConfig"].(map[string]any)
	sum, _ := cfg["md5"].(string)
	if !ok || sum == "" || sum != clientMD5 {
		return detail
	}
	copy := make(map[string]any, len(row)-1)
	for key, value := range row {
		if key != "detailConfig" {
			copy[key] = value
		}
	}
	return copy
}
