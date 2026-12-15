package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const lycheeWorldAccount = "\x00system/lychee"

func lycheeWorldInitial() *storage.Role {
	return &storage.Role{ID: 9000000000064, Account: lycheeWorldAccount, Attributes: map[string]any{}}
}

func (m *Module) registerLycheeFoundation(reg *message.Registry) {
	m.registerLycheeFoundationWorld(reg, lycheeWorldAccount, unionAccount, unionInitial)
}
func (m *Module) registerLycheeFoundationWorld(reg *message.Registry, world, unions string, initUnions func() *storage.Role) {
	reg.Register("lychee", "getBaseData", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected lychee base arguments")}, nil
			}
		}
		actualRoles, err := m.unionRankingParticipants(unions, initUnions)
		if err != nil {
			return message.Result{}, err
		}
		var base gameplay.LycheeBase
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { r := lycheeWorldInitial(); r.Account = world; return r }, unions: initUnions, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
			actor := roles[s.Account]
			if actor.ID != s.RoleID {
				return gameplay.Deny("lychee role ownership mismatch")
			}
			var er error
			base, er = m.Context.Engine.LycheeBaseData(roles[world], roles[unions], actor, actualRoles)
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if gameplay.Get(r, 1052) != base.UnionID {
				return nil, gameplay.Deny("lychee union changed; refresh base data")
			}
			return base, nil
		})
	})
}
