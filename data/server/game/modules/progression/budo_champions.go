package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBudoChampions(reg *message.Registry) {
	for _, op := range []string{"finalRank", "getRoster"} {
		reg.Register("budo", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("invalid budo champion request")
			}
			id, iok := message.Integer(obj["activityId"])
			session, sok := message.Integer(obj["session"])
			if !iok || !sok || id != gameplay.BudoActivityID || session <= 0 || session > 9007199254740991 {
				return bad("invalid budo champion selector")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			server := gameplay.Get(actor, 1061)
			if actor.ID != s.RoleID || server <= 0 {
				return bad("budo role mismatch")
			}
			world := fmt.Sprintf("\x00system/budo/864/%d", server)
			shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role { return &storage.Role{Account: world, ID: 9000000000864} })
			if err != nil {
				return message.Result{}, err
			}
			data, err := m.Context.Engine.BudoChampions(shared, actor, id, session)
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
		})
	}
}
