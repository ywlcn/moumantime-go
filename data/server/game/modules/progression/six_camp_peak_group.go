package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func sixCampPeakActivityGroupRequest(data any) bool {
	if id, ok := message.Integer(data); ok {
		return id == gameplay.SixCampPeakActivityID
	}
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == gameplay.SixCampPeakActivityID
}

func (m *Module) sixCampPeakActivityGroup(s *message.Session, q proto.Request, world string) (message.Result, error) {
	if obj, err := message.Object(q.Data); err == nil && len(obj) != 1 {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp peak group fields")}, nil
	}
	var data any
	_, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("six camp role ownership mismatch")
		}
		var er error
		data, er = m.Context.Engine.SixCampPeakActivityGroup(rs[world], rs[s.Account])
		return er
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
}
