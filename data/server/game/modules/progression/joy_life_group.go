package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func joyLifeActivityGroupRequest(data any) bool {
	if id, ok := message.Integer(data); ok {
		return (id == gameplay.JoyLifeActivityID || id == gameplay.JoyLifeCivilizationActivityID || id == gameplay.JoyLifeCivilizationAgainActivityID)
	}
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && (id == gameplay.JoyLifeActivityID || id == gameplay.JoyLifeCivilizationActivityID || id == gameplay.JoyLifeCivilizationAgainActivityID)
}

func (m *Module) joyLifeActivityGroup(s *message.Session, q proto.Request, world string) (message.Result, error) {
	if obj, err := message.Object(q.Data); err == nil && len(obj) != 1 {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life group fields")}, nil
	}
	var data any
	_, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("joy life role ownership mismatch")
		}
		var er error
		id, _ := message.Integer(q.Data)
		if obj, err := message.Object(q.Data); err == nil {
			id, _ = message.Integer(obj["activityId"])
		}
		if id == 817 {
			data, er = m.Context.Engine.JoyLifeSkyActivityGroup(rs[world], rs[s.Account])
		} else if id == 816 {
			data, er = m.Context.Engine.JoyLifeCivilActivityGroup(rs[world], rs[s.Account])
		} else {
			data, er = m.Context.Engine.JoyLifeActivityGroup(rs[world], rs[s.Account])
		}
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
