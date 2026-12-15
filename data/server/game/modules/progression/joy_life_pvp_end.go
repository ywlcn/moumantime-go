package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifePVPEnd(reg *message.Registry, world string) {
	reg.Register("joyLife", "getPvpEndData", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		id, ok := message.Integer(obj["activityId"])
		if err != nil || !ok || (id != 814 && id != 816 && id != 817) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life end request")}, nil
		}
		var out any
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("end summary role mismatch")
			}
			var er error
			if id == 817 {
				out, er = m.Context.Engine.JoyLifeSkyPVPEnd(rs[world], rs[s.Account], id)
			} else if id == 816 {
				out, er = m.Context.Engine.JoyLifeCivilPVPEnd(rs[world], rs[s.Account], id)
			} else {
				out, er = m.Context.Engine.JoyLifePVPEnd(rs[world], rs[s.Account], id)
			}
			return er
		})
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
