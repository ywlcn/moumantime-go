package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerGrades(reg *message.Registry) {
	m.registerGradesWorld(reg, unionAccount)
}
func (m *Module) registerGradesWorld(reg *message.Registry, world string) {
	reg.Register("grade", "rank", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected grade rank arguments")}, nil
			}
		}
		roles, err := m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"1061", "49001", "62099"}})
		if err != nil {
			return message.Result{}, err
		}
		return m.Context.ReadCommitted(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.GradeRank(r, roles) })
	})
	reg.Register("grade", "setting", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 1 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid grade quota request")}, nil
		}
		raw, ok := obj["setting"].([]any)
		if !ok || len(raw) != 4 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid grade quota entries")}, nil
		}
		settings := []gameplay.GradeQuota{}
		for _, v := range raw {
			entry, er := message.Object(v)
			if er != nil || len(entry) != 2 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid grade quota entry")}, nil
			}
			grade, a := message.Integer(entry["grade"])
			count, b := message.Integer(entry["count"])
			if !a || !b {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid grade quota numbers")}, nil
			}
			settings = append(settings, gameplay.GradeQuota{Grade: grade, Count: count})
		}
		for retry := 0; retry < 3; retry++ {
			initialWorld := func() *storage.Role { r := unionInitial(); r.Account = world; return r }
			shared, er := m.Context.Store.LoadOrCreate(world, initialWorld)
			if er != nil {
				return message.Result{}, er
			}
			accounts, er := gameplay.UnionParticipants(shared, s.RoleID, 0, 0)
			if er != nil {
				return message.Result{}, er
			}
			init := map[string]func() *storage.Role{world: initialWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, account := range accounts {
				account := account
				init[account] = func() *storage.Role { return m.Context.Initialize(account) }
			}
			roles, er := m.Context.Store.TransactionMany(init, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("grade role ownership mismatch")
				}
				required, err := gameplay.UnionParticipants(roles[world], s.RoleID, 0, 0)
				if err != nil {
					return err
				}
				for _, account := range required {
					if roles[account] == nil {
						return gameplay.ErrUnionParticipants
					}
				}
				return m.Context.Engine.GradeSetting(roles[world], actor, roles, settings)
			})
			if errors.Is(er, gameplay.ErrUnionParticipants) {
				continue
			}
			if er != nil {
				if gameplay.IsRefusal(er) {
					return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
				}
				return message.Result{}, er
			}
			for account := range roles {
				if account != world {
					m.Context.MarkChanged(account)
				}
			}
			dt, er := roles[s.Account].Snapshot()
			if er != nil {
				return message.Result{}, er
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}, Changed: dt}}, nil
		}
		return message.Result{Response: proto.Refuse(q.Sequence, "union changed; retry grade request")}, nil
	})
}
