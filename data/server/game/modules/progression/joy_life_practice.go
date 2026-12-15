package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifePractice(reg *message.Registry, worlds ...string) {
	for _, op := range []string{"getUserDataForEnterActivity", "enterSecondMenu", "leaveSecondMenu", "getChangeData", "startMeditate"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := egyptRequest(q, "activityId")
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life practice request")}, nil
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || (id != gameplay.JoyLifeActivityID && gameplay.JoyLifeCivilizationKind(id) == 0) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life activity")}, nil
			}
			result, er := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID {
					return nil, gameplay.Deny("joy life role ownership mismatch")
				}
				if gameplay.JoyLifeCivilizationKind(id) != 0 {
					return m.Context.Engine.JoyLifeCivilizationCommand(r, op, id)
				}
				return m.Context.Engine.JoyLifePracticeCommand(r, op, id)
			})
			if id == 817 || er != nil || result.Response.Code != nil || op != "getUserDataForEnterActivity" || len(worlds) == 0 {
				return result, er
			}
			var pending bool
			world := worlds[0]
			_, er = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("joy life role mismatch")
				}
				var inner error
				if id == 816 {
					pending, inner = m.Context.Engine.JoyLifeCivilPVPEndPending(rs[world], rs[s.Account])
				} else {
					pending, inner = m.Context.Engine.JoyLifePVPEndPending(rs[world], rs[s.Account])
				}
				return inner
			})
			if er != nil {
				return message.Result{}, er
			}
			result.BeforeResponse = append(result.BeforeResponse, proto.Push{Sequence: -3, OpCode: 214179, Data: map[string]any{"activityData": map[string]any{"showEnd": pending}}})
			return result, nil
		})
	}
}
