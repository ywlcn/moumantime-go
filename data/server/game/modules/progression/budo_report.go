package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBudoReport(reg *message.Registry) {
	reg.Register("budo", "report", func(s *message.Session, q proto.Request) (message.Result, error) {
		refuse := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 1 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
			return refuse("invalid budo report request")
		}
		id, ok := message.Integer(obj["activityId"])
		if !ok || id != gameplay.BudoActivityID {
			return refuse("invalid budo activity")
		}
		role, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		if role.ID != s.RoleID {
			return refuse("budo role mismatch")
		}
		data, err := m.Context.Engine.BudoReport(role, id)
		if gameplay.IsRefusal(err) {
			return refuse(err.Error())
		}
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
