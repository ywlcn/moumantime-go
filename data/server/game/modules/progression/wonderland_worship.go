package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) wonderlandWorship(s *message.Session, q proto.Request, world string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland request")}, nil
	}
	obj, parseErr := egyptRequest(q, "activityId")
	if parseErr != nil {
		return bad()
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || id != 819 {
		return bad()
	}
	initialWorld := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	if actor.ID != s.RoleID {
		return bad()
	}
	retry := errors.New("wonderland members changed")
	for attempt := 0; attempt < 3; attempt++ {
		shared, er := m.Context.Store.LoadOrCreate(world, initialWorld)
		if er != nil {
			return message.Result{}, er
		}
		accounts, er := m.Context.Engine.WonderlandRankAccounts(shared, actor)
		if er != nil {
			if gameplay.IsRefusal(er) {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			return message.Result{}, er
		}
		makers := map[string]func() *storage.Role{world: initialWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
		for _, account := range accounts {
			if account == world {
				return bad()
			}
			makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
		}
		var out any
		_, er = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			current, inner := m.Context.Engine.WonderlandRankAccounts(rs[world], rs[s.Account])
			if inner != nil {
				return inner
			}
			for _, account := range current {
				if rs[account] == nil {
					return retry
				}
			}
			out, inner = m.Context.Engine.WonderlandWorship(rs[world], rs[s.Account], rs)
			return inner
		})
		if errors.Is(er, retry) {
			continue
		}
		if er != nil {
			if gameplay.IsRefusal(er) {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			return message.Result{}, er
		}
		m.Context.MarkChanged(s.Account)
		out = map[string]any{"awardData": out}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "wonderland membership changed; retry")}, nil
}

func (m *Module) registerWonderlandWorship(reg *message.Registry, world string) {
	reg.Register("wonderland", "worship", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.wonderlandWorship(s, q, world)
	})
}
