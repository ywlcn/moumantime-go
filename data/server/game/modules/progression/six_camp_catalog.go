package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func sixCampCatalogRequestID(q proto.Request) int64 {
	obj, _ := message.Object(q.Data)
	id, _ := message.Integer(obj["activityId"])
	if id == 812 || id == 815 {
		return id
	}
	return sixCampVariantRequestID(q)
}

func (m *Module) sixCampCatalogRequest(world string, s *message.Session, q proto.Request, mode string) (message.Result, error) {
	refuse := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp catalog request")}, nil
	}
	if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
		return refuse()
	}
	obj, err := message.Object(q.Data)
	if err != nil {
		return refuse()
	}
	id := sixCampCatalogRequestID(q)
	if id == 0 {
		return refuse()
	}
	allowed := map[string]bool{"activityId": true}
	kind := int64(0)
	var ids []int64
	switch mode {
	case "gainFloorAward":
		allowed["floorId"] = true
		floor, valid := message.Integer(obj["floorId"])
		if !valid || floor != 10000 {
			return refuse()
		}
	case "buyMall":
		allowed["mallId"], allowed["count"] = true, true
	case "getConditionRewards":
		allowed["idList"] = true
		ids, err = integers(obj["idList"])
		if err != nil || len(ids) == 0 || len(ids) > 9 {
			return refuse()
		}
	default:
		field := "rankType"
		if mode == "getRankReward" || mode == "getRank" {
			field = "rankTid"
		}
		allowed[field] = true
		allowed["param"] = true
		if mode == "list" {
			allowed["bigRankType"] = true
		}
		var ok bool
		kind, ok = message.Integer(obj[field])
		if !ok || (kind != 1 && kind != 2) {
			return refuse()
		}
		if param, exists := obj["param"]; exists && param != nil && param != "" && param != "0" {
			n, valid := message.Integer(param)
			if !valid || n != 0 {
				return refuse()
			}
		}
	}
	for k := range obj {
		if !allowed[k] {
			return refuse()
		}
	}
	if mode != "buyMall" && sixCampVariantRequestID(q) == 0 && id != gameplay.SixCampActivityID {
		return refuse()
	}
	mutates := mode == "buyMall" || mode == "getConditionRewards" || mode == "getRankReward" || mode == "getCommonRankReward" || mode == "gainFloorAward"
	nonce := ""
	if mutates {
		var stale bool
		nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return refuse()
		}
	}
	maker := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	// Rank rendering needs actual guild leaders and member identities. Recheck under the world lock.
	if mode != "buyMall" && mode != "getConditionRewards" {
		shared, er := m.Context.Store.LoadOrCreate(world, maker)
		if er != nil {
			return message.Result{}, er
		}
		unions, er := gameplay.ReadUnions(shared)
		if er != nil {
			return message.Result{}, er
		}
		for _, guild := range unions.Guilds {
			for _, member := range guild.Members {
				acc := member.Account
				if acc != "" && acc != world {
					makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
				}
			}
		}
	}
	var data, detail any
	roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		actor := rs[s.Account]
		if actor.ID != s.RoleID || actor.Account != s.Account {
			return gameplay.Deny("six camp actor changed")
		}
		observed := map[string]any{}
		if mutates {
			if er := m.Context.Engine.Sync(actor); er != nil {
				return er
			}
			for k, v := range actor.Attributes {
				observed[k] = v
			}
		}
		run := func(r *storage.Role) (any, error) {
			switch mode {
			case "gainFloorAward":
				return m.Context.Engine.SixCampVariantGainFloorAward(rs[world], r, gameconfig.Row(obj))
			case "buyMall":
				return m.Context.Engine.SixCampCatalogShopBuy(r, obj)
			case "getConditionRewards":
				return m.Context.Engine.SixCampVariantAchievementClaim(rs[world], r, id, ids)
			case "list":
				return m.Context.Engine.SixCampVariantActivityRankList(rs[world], r, rs, gameconfig.Row(obj))
			default:
				if id == gameplay.SixCampActivityID {
					return m.Context.Engine.SixCampRankReward(rs[world], r, rs, kind, mutates)
				}
				return m.Context.Engine.SixCampVariantRankReward(rs[world], r, rs, id, kind, mutates)
			}
		}
		var er error
		if mutates {
			data, er = m.Context.Engine.LimitedReceipt(actor, nonce, q.Sequence, "activity."+mode, obj, run)
		} else {
			data, er = run(actor)
		}
		if er == gameplay.ErrUnionParticipants {
			return gameplay.Deny("six camp participants changed; retry")
		}
		if er != nil {
			return er
		}
		if mutates {
			if er = m.Context.Engine.Sync(actor); er != nil {
				return er
			}
			if er = m.Context.Engine.ObserveActivities(actor, observed); er != nil {
				return er
			}
			detail, er = m.Context.Engine.ActivityDetail(actor, id)
		}
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	if mode == "getRankReward" {
		if x, ok := data.(map[string]any); ok {
			data = x["awardData"]
		}
	}
	res := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}
	if detail != nil {
		res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}})
	}
	return res, nil
}
