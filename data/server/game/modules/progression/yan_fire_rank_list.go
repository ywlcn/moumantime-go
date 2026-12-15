package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) yanFireRankList(s *message.Session, q proto.Request, world string, kind, camp int64) (message.Result, error) {
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	shared, err := m.Context.Store.LoadOrCreate(world, makers[world])
	if err != nil {
		return message.Result{}, err
	}
	unions, err := gameplay.ReadUnions(shared)
	if err != nil {
		return message.Result{}, err
	}
	for _, g := range unions.Guilds {
		for _, member := range g.Members {
			acc := member.Account
			if acc != "" && acc != world {
				makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
			}
		}
	}
	frozen, err := gameplay.YanFireSettlementAccounts(shared)
	if err != nil {
		return message.Result{}, err
	}
	for _, acc := range frozen {
		if acc != "" && acc != world {
			makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
		}
	}
	var data any
	_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("yan fire rank ownership mismatch")
		}
		var er error
		data, er = m.Context.Engine.YanFireRankList(rs[world], rs[s.Account], rs, kind, camp)
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
}
