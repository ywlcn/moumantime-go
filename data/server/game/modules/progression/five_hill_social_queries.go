package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFiveHillSocialQueries(reg *message.Registry) {
	for _, op := range []string{"getTeamMateIdList", "getFogAssistList"} {
		reg.Register("fiveHill", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("invalid five hill social request")
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != gameplay.FiveHillActivityID {
				return bad("invalid five hill activity")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			server := gameplay.Get(actor, 1061)
			if actor.ID != s.RoleID || server <= 0 {
				return bad("five hill role mismatch")
			}
			world := fmt.Sprintf("\x00system/five-hill/%d/%d", id, server)
			shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000863, Account: world, Attributes: map[string]any{}}
			})
			if err != nil {
				return message.Result{}, err
			}
			data, err := m.Context.Engine.FiveHillSocialQuery(shared, actor, id, op)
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
