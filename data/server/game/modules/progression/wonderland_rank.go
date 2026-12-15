package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) wonderlandRankRequest(s *message.Session, q proto.Request, world string, kind, partition int64) (message.Result, error) {
	var err error
	initWorld := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	initial := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	retry := errors.New("wonderland roster changed")
	for attempt := 0; attempt < 16; attempt++ {
		var accounts []string
		_, err = m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			var er error
			accounts, er = m.Context.Engine.WonderlandRankAccounts(rs[world], rs[s.Account])
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		makers := map[string]func() *storage.Role{}
		for a, f := range initial {
			makers[a] = f
		}
		for _, a := range accounts {
			if _, exists := makers[a]; !exists {
				makers[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
			}
		}
		var out any
		committed, txErr := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			current, er := m.Context.Engine.WonderlandRankAccounts(rs[world], rs[s.Account])
			if er != nil {
				return er
			}
			for _, a := range current {
				if rs[a] != nil && (rs[a].ID <= 0 || rs[a].Account != a) {
					return gameplay.Deny("wonderland actual participant unavailable")
				}
				if rs[a] == nil {
					return retry
				}
			}
			out, er = m.Context.Engine.WonderlandRank(rs[world], rs[s.Account], rs, kind, partition)
			return er
		})
		err = txErr
		if errors.Is(err, retry) {
			continue
		}
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		changed, snapErr := committed[s.Account].Snapshot()
		if snapErr != nil {
			return message.Result{}, snapErr
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "wonderland membership changed; retry")}, nil
}
