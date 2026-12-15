package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) chaosExploreRankRequest(s *message.Session, q proto.Request, world string, partition int64) (message.Result, error) {
	var out any
	_, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("chaos rank actor mismatch")
		}
		var er error
		out, er = m.Context.Engine.ChaosExploreRank(rs[world], rs[s.Account], partition)
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
}
