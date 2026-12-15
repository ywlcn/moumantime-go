package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMail(reg *message.Registry) {
	for _, op := range []string{"read", "getReward", "getAllReward", "delete", "deleteAll"} {
		op := op
		reg.Register("mail", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			var list []*gameplay.Mail
			out, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				var id int64
				if op != "getAllReward" {
					obj, err := message.Object(q.Data)
					if err != nil || len(obj) != 1 {
						return nil, gameplay.Deny("invalid mail request")
					}
					field := "mailUid"
					if op == "deleteAll" {
						field = "mailType"
					}
					var ok bool
					id, ok = message.Integer(obj[field])
					if !ok {
						return nil, gameplay.Deny("invalid mail identifier")
					}
				} else if q.Data != nil {
					obj, er := message.Object(q.Data)
					if er != nil || len(obj) != 0 {
						return nil, gameplay.Deny("unexpected mail reward arguments")
					}
				}
				a, err := m.Context.Engine.MailAction(r, op, id)
				if err != nil {
					return nil, err
				}
				list, err = m.Context.Engine.MailList(r)
				if err != nil {
					return nil, err
				}
				if op == "getReward" || op == "getAllReward" {
					return a, nil
				}
				return map[string]any{}, nil
			})
			if err == nil && out.Response.Code == nil {
				out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 551, Data: map[string]any{"mailList": list}})
			}
			return out, err
		})
	}
}
