package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMonster(reg *message.Registry) {
	reg.Register("monster", "fight", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid monster request")
			}
			tid, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid monster ID")
			}
			return m.Context.Engine.MonsterFight(r, tid)
		})
	})
	reg.Register("monster", "gainRankAward", func(s *message.Session, q proto.Request) (message.Result, error) {
		roles, err := m.Context.Store.RolesByAccount([]string{s.Account})
		if err != nil {
			return message.Result{}, err
		}
		actor := roles[s.Account]
		if actor == nil || actor.ID != s.RoleID {
			return message.Result{Response: proto.Refuse(q.Sequence, "role ownership mismatch")}, nil
		}
		day, score, err := m.Context.Engine.MonsterRewardScope(actor)
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		ahead, err := m.Context.Store.MonsterRankAhead(day, score, actor.ID)
		if err != nil {
			return message.Result{}, err
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			return m.Context.Engine.MonsterRankAwardIndexed(r, day, score, ahead)
		})
	})
}
