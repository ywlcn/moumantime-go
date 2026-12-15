package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const ageRankAccount = "\x00system/age-ranks"

func ageRankInitial(account string) *storage.Role {
	return &storage.Role{ID: 9000000000007, Account: account, Attributes: map[string]any{}}
}
func (m *Module) registerAgeRanks(reg *message.Registry) { m.registerAgeRankWorld(reg, ageRankAccount) }
func (m *Module) registerAgeRankWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getAgeRankList", "getAgeRankAward", "getAgeRankLimitAward"} {
		reg.Register("leader", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid age rank request")}, nil
			}
			id, valid := message.Integer(obj["tid"])
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid age rank id")}, nil
			}
			actors, err := m.Context.Store.RolesByAccount([]string{s.Account})
			if err != nil {
				return message.Result{}, err
			}
			actor := actors[s.Account]
			if actor == nil || actor.ID != s.RoleID {
				return message.Result{Response: proto.Refuse(q.Sequence, "age rank role ownership mismatch")}, nil
			}
			server := gameplay.Get(actor, 1061)
			all, err := m.Context.Store.AgeRankParticipants(server, m.Context.Engine.AgeRankingIDs(), m.Context.Engine.Sec())
			if err != nil {
				return message.Result{}, err
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { return ageRankInitial(world) }, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				r := roles[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("age rank role ownership mismatch")
				}
				if gameplay.Get(r, 1061) != server {
					return gameplay.Deny("age rank server changed; retry")
				}
				if er := m.Context.Engine.Sync(r); er != nil {
					return er
				}
				observed := map[string]any{}
				for key, value := range r.Attributes {
					observed[key] = value
				}
				var er error
				data, er = m.Context.Engine.AgeRankCommand(roles[world], r, all, id, op)
				if er != nil {
					return er
				}
				if er = m.Context.Engine.Sync(r); er != nil {
					return er
				}
				return m.Context.Engine.ObserveActivities(r, observed)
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
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
