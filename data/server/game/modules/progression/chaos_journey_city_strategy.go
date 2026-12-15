package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCityStrategy(reg *message.Registry, world string) {
	for _, op := range []string{"cityWarUseStrategy"} {
		op := op
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos roster request")}, nil
			}
			fields := []string{"activityId", "targetUnionId"}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok {
				return bad()
			}
			target, ok := message.Integer(obj["targetUnionId"])
			if !ok {
				return bad()
			}
			initWorld := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			initial := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			retry := errors.New("chaos roster changed")
			for attempt := 0; attempt < 16; attempt++ {
				var accounts []string
				_, err = m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("chaos role mismatch")
					}
					var er error
					accounts, er = m.Context.Engine.ChaosCityTopAccounts(rs[world], rs[s.Account], activity)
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
				committed, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("chaos role mismatch")
					}
					current, er := m.Context.Engine.ChaosCityTopAccounts(rs[world], rs[s.Account], activity)
					if er != nil {
						return er
					}
					for _, a := range current {
						if rs[a] == nil {
							return retry
						}
					}
					out, er = m.Context.Engine.ChaosCityStrategy(rs[world], rs[s.Account], rs, activity, target)
					return er
				})
				if errors.Is(err, retry) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				if err != nil {
					return message.Result{}, err
				}
				changes, err := committed[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				data := out.(map[string]any)
				notice := m.Context.Engine.ChaosStrategyNotice(world, data)
				for _, account := range accounts {
					if account != s.Account {
						m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2700079, Data: notice})
					}
				}
				m.Context.MarkChanged(s.Account)
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changes}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "chaos membership changed; retry")}, nil
		})
	}
}
