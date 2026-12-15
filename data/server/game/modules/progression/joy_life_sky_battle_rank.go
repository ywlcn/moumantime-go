package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func skyRepairBattleRankRequest(data any) bool {
	obj, er := message.Object(data)
	if er != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == 817
}
func (m *Module) skyRepairBattleRank(s *message.Session, q proto.Request, world, op string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid civilization battle rank request")}, nil
	}
	obj, er := message.Object(q.Data)
	if er != nil {
		return bad()
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || id != 817 {
		return bad()
	}
	field := "rankType"
	if op == "getRank" {
		field = "rankTid"
	}
	tid, ok := message.Integer(obj[field])
	if !ok || tid != 1204 && tid != 1205 {
		return bad()
	}
	limit := m.Context.Engine.Config.Get("Rank", tid).N("show_rank")
	if limit < 1 || limit > 200 {
		return bad()
	}
	for key, raw := range obj {
		switch key {
		case "activityId", field:
		case "count":
			if op != "getRank" {
				return bad()
			}
			n, valid := message.Integer(raw)
			if !valid || n < 1 || n > limit {
				return bad()
			}
			limit = n
		case "bigRankType":
			if op != "list" {
				return bad()
			}
			if raw != nil {
				n, valid := message.Integer(raw)
				if !valid || n != 0 {
					return bad()
				}
			}
		default:
			return bad()
		}
	}
	var data any
	_, er = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("civilization rank role mismatch")
		}
		var err error
		data, err = m.Context.Engine.JoyLifeSkyBattleRank(rs[world], rs[s.Account], tid, limit, op)
		return err
	})
	if gameplay.IsRefusal(er) {
		return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
	}
	if er != nil {
		return message.Result{}, er
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
}
