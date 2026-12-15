package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

// Candidate only: not called from RegisterHandlers until the real mass producer
// and its native lifecycle are implemented and verified.
func (m *Module) registerUnionShareGift(reg *message.Registry, world string) {
	for _, op := range []string{"login", "get", "receive"} {
		reg.Register("unionShareGift", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid union gift request")}, nil
			}
			args, err := message.Object(q.Data)
			if err != nil {
				return bad()
			}
			unionID, ok := message.Integer(args["unionId"])
			if !ok || unionID < 1 || unionID > 9007199254740991 {
				return bad()
			}
			giftID := int64(0)
			if op == "login" {
				if len(args) != 1 {
					return bad()
				}
			} else {
				if len(args) != 2 {
					return bad()
				}
				giftID, ok = message.Integer(args["giftId"])
				if !ok || giftID < 1 || giftID > 9007199254740991 {
					return bad()
				}
			}
			var out any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("union gift owner mismatch")
				}
				var er error
				out, er = m.Context.Engine.UnionShareGift(roles[world], actor, op, unionID, giftID)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: out}
			if op == "receive" {
				response.Changed, err = roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				m.Context.MarkChanged(s.Account)
				notices, noticeErr := gameplay.UnionShareGiftDeliveries(roles[world], giftID, false)
				if noticeErr != nil {
					return message.Result{}, noticeErr
				}
				for _, notice := range notices {
					m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.OpCode, Data: &gameplay.UnionSharePush{World: world, GiftID: giftID}})
				}
			}
			return message.Result{Response: response}, nil
		})
	}
}
