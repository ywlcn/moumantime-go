package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandRoster(reg *message.Registry, world string) {
	reg.Register("wonderland", "unionUserList", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland roster request")}, nil
		}
		obj, err := egyptRequest(q, "activityId", "unionId", "userIds")
		if err != nil {
			return bad()
		}
		activity, ok := message.Integer(obj["activityId"])
		if !ok || activity != 819 {
			return bad()
		}
		union := int64(0)
		if obj["unionId"] != nil {
			union, ok = message.Integer(obj["unionId"])
			if !ok || union < 0 {
				return bad()
			}
		}
		raw, ok := obj["userIds"].([]any)
		if !ok || len(raw) > 100 {
			return bad()
		}
		ids := []int64{}
		for _, v := range raw {
			id, ok := message.Integer(v)
			if !ok || id <= 0 {
				return bad()
			}
			ids = append(ids, id)
		}
		fail := func(err error) (message.Result, error) {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		for retry := 0; retry < 3; retry++ {
			makeWorld := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			shared, er := m.Context.Store.LoadOrCreate(world, makeWorld)
			if er != nil {
				return fail(er)
			}
			actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if er != nil {
				return fail(er)
			}
			accounts, er := m.Context.Engine.WonderlandRosterQueryAccounts(shared, actor, union)
			if er != nil {
				return fail(er)
			}
			makers := map[string]func() *storage.Role{world: makeWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for account := range accounts {
				if account == s.Account {
					continue
				}
				makers[account] = func() *storage.Role { return &storage.Role{Account: account} }
			}
			var out any
			_, er = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("wonderland role mismatch")
				}
				var inner error
				out, inner = m.Context.Engine.WonderlandRoster(rs[world], rs[s.Account], rs, activity, union, ids)
				return inner
			})
			if errors.Is(er, gameplay.ErrUnionParticipants) {
				continue
			}
			if er != nil {
				return fail(er)
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		}
		return message.Result{Response: proto.Refuse(q.Sequence, "wonderland members changed")}, nil
	})
}
