package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const redeemCodesAccount = "\x00system/redeem-codes"

func redeemCodesInitial() *storage.Role {
	return &storage.Role{ID: 9000000000201, Account: redeemCodesAccount, Attributes: map[string]any{}}
}
func (m *Module) registerRedeemCodes(reg *message.Registry) {
	reg.Register("cdkey", "exchange", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 1 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid redemption request")}, nil
		}
		code, ok := obj["codeStr"].(string)
		if !ok {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid redemption code")}, nil
		}
		var award *gameplay.Award
		roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{redeemCodesAccount: redeemCodesInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
			actor := roles[s.Account]
			if actor.ID != s.RoleID {
				return gameplay.Deny("role ownership mismatch")
			}
			if err := m.Context.Engine.Sync(actor); err != nil {
				return err
			}
			var err error
			award, err = m.Context.Engine.RedeemCode(roles[redeemCodesAccount], actor, code)
			if err != nil {
				return err
			}
			return m.Context.Engine.Sync(actor)
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		dt, err := roles[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		m.Context.MarkChanged(s.Account)
		pushes := []proto.Push{}
		treasures, err := m.Context.Engine.TreasureSnapshot(roles[s.Account])
		if err != nil {
			return message.Result{}, err
		}
		if len(treasures) > 0 {
			pushes = append(pushes, proto.Push{Sequence: -3, OpCode: 5013002, Data: treasures})
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: award, Changed: dt}, Pushes: pushes}, nil
	})
}
