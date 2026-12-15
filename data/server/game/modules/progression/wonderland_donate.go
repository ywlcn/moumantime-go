package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) wonderlandDonate(s *message.Session, q proto.Request, world string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland request")}, nil
	}
	obj, parseErr := egyptRequest(q, "activityId", "propNum")
	if parseErr != nil {
		return bad()
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || id != 819 {
		return bad()
	}
	num, valid := message.Integer(obj["propNum"])
	if !valid || num < 1 || num > 100 {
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
		accounts, er := m.Context.Engine.WonderlandRosterAccounts(shared, actor)
		if er != nil {
			if gameplay.IsRefusal(er) {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			return message.Result{}, er
		}
		makers := map[string]func() *storage.Role{world: initialWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
		for account := range accounts {
			if account == world {
				return bad()
			}
			makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
		}
		var out any
		var views map[string]any
		_, er = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			current, inner := m.Context.Engine.WonderlandRosterAccounts(rs[world], rs[s.Account])
			if inner != nil {
				return inner
			}
			for account := range current {
				if rs[account] == nil {
					return retry
				}
			}
			out, views, inner = m.Context.Engine.WonderlandDonate(rs[world], rs[s.Account], rs, num)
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
		for account, data := range views {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 28857, Data: map[string]any{"userData": data}})
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "wonderland membership changed; retry")}, nil
}

func (m *Module) registerWonderlandDonate(reg *message.Registry, world string) {
	reg.Register("wonderland", "donate", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.wonderlandDonate(s, q, world)
	})
}
