package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

// Only the alliance achievement needs a shared world. Claims for the five task
// catalogs share this wrapper so refreshed condition values accompany the award.
func expandedActivityTaskRequest(q proto.Request, op string) bool {
	if op == "detailList" {
		list, _ := q.Data.([]any)
		for _, v := range list {
			obj, _ := message.Object(v)
			id, _ := message.Integer(obj["activityId"])
			if id == 818 {
				return true
			}
		}
		return false
	}
	obj, _ := message.Object(q.Data)
	id, _ := message.Integer(obj["activityId"])
	if op == "detail" {
		return id == 818
	}
	if op != "getConditionRewards" || !gameplay.ExpandedActivityTaskKnown(id) {
		return false
	}
	ids, _ := integers(obj["idList"])
	for _, cid := range ids {
		if gameplay.ExpandedActivityTaskID(id, cid) || id == 818 && gameplay.IsChaosFundCondition(cid) {
			return true
		}
	}
	return false
}

func (m *Module) expandedActivityTasks(s *message.Session, q proto.Request, op string) (message.Result, error) {
	refuse := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
		return refuse("expanded task actor unavailable")
	}
	obj, _ := message.Object(q.Data)
	id, _ := message.Integer(obj["activityId"])
	var ids []int64
	if op == "buyMall" {
		mid, mok := message.Integer(obj["mallId"])
		count, cok := message.Integer(obj["count"])
		if id != 818 || len(obj) != 3 || !mok || mid <= 0 || !cok || count <= 0 || count > 100 {
			return refuse("invalid chaos shop request")
		}
	}
	if op == "getBattlePassRewards" || op == "getFundsAward" {
		if id != 818 {
			return refuse("invalid chaos fund activity")
		}
		for key := range obj {
			if key != "activityId" && !(op == "getBattlePassRewards" && key == "idList") {
				return refuse("invalid chaos fund fields")
			}
		}
	}
	if op == "getConditionRewards" {
		var err error
		ids, err = integers(obj["idList"])
		if err != nil || len(ids) == 0 || len(ids) > 100 {
			return refuse("invalid expanded task ids")
		}
		for k := range obj {
			if k != "activityId" && k != "idList" {
				return refuse("invalid expanded task fields")
			}
		}
	}
	nonce := ""
	if op == "getConditionRewards" || op == "buyMall" || op == "getBattlePassRewards" || op == "getFundsAward" {
		var stale bool
		var err error
		nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return refuse("stale expanded task request")
		}
	}
	invites, err := m.Context.Store.InvitationCount(s.Account)
	if err != nil {
		return message.Result{}, err
	}
	makers := map[string]func() *storage.Role{unionAccount: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: unionAccount, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	var data any
	details := []any{}
	roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		actor, world := rs[s.Account], rs[unionAccount]
		e := m.Context.Engine
		if actor.ID != s.RoleID || actor.Account != s.Account {
			return gameplay.Deny("expanded task actor changed")
		}
		if actor.State == nil {
			actor.State = map[string]int64{}
		}
		actor.State["invite:count"] = max(actor.State["invite:count"], invites)
		if er := e.Sync(actor); er != nil {
			return er
		}
		detail := func(activity int64) (any, error) {
			v, er := e.ActivityDetail(actor, activity)
			if er != nil {
				return nil, er
			}
			if activity == 818 {
				return e.DecorateExpandedActivityTasks(world, actor, activity, v)
			}
			return v, nil
		}
		switch op {
		case "detailList":
			list, ok := q.Data.([]any)
			if !ok || len(list) > 256 {
				return gameplay.Deny("invalid activity list")
			}
			seen := map[int64]bool{}
			for _, v := range list {
				o, er := message.Object(v)
				if er != nil {
					return gameplay.Deny("invalid activity")
				}
				a, ok := message.Integer(o["activityId"])
				if !ok || a <= 0 || seen[a] {
					return gameplay.Deny("invalid activity ID")
				}
				seen[a] = true
				d, er := detail(a)
				if er != nil {
					return er
				}
				details = append(details, d)
			}
			data = map[string]any{}
		case "detail":
			d, er := detail(id)
			if er != nil {
				return er
			}
			data = map[string]any{"activity": d}
		case "getConditionRewards", "buyMall", "getBattlePassRewards", "getFundsAward":
			var er error
			observed := map[string]any{}
			for k, v := range actor.Attributes {
				observed[k] = v
			}
			data, er = e.LimitedReceipt(actor, nonce, q.Sequence, "activity."+op, obj, func(r *storage.Role) (any, error) {
				if op != "getConditionRewards" {
					return e.GenericActivityCommand(r, id, op, obj)
				}
				if id == 818 {
					fundCount := 0
					for _, cid := range ids {
						if gameplay.IsChaosFundCondition(cid) {
							fundCount++
						}
					}
					if fundCount > 0 {
						if fundCount != len(ids) {
							return nil, gameplay.Deny("mixed chaos fund and task request")
						}
						return e.ChaosFundClaim(r, id, ids, false)
					}
				}
				return e.ExpandedActivityTaskClaim(world, r, id, ids)
			})
			if er != nil {
				return er
			}
			if er = e.Sync(actor); er != nil {
				return er
			}
			if er = e.ObserveActivities(actor, observed); er != nil {
				return er
			}
			d, er := detail(id)
			if er != nil {
				return er
			}
			details = append(details, d)
		default:
			return gameplay.Deny("invalid expanded task operation")
		}
		return nil
	})
	if gameplay.IsRefusal(err) {
		return refuse(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	res := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}
	if len(details) > 0 {
		res.Pushes = append(res.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": details}})
		for _, d := range details {
			res.Pushes = appendTreasureHuntingDetail(res.Pushes, d)
		}
	}
	return res, nil
}
