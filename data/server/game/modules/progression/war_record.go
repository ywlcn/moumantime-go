package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarRecord(reg *message.Registry, world string) {
	for _, op := range []string{"getRecord", "getFightAward"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			_, err := egyptRequest(q)
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if err != nil {
				return bad("invalid first occupation request")
			}
			initial := func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
			}
			makers := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			shared, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.WarAssaultParticipants(shared)
			if err != nil {
				return message.Result{}, err
			}
			for _, acc := range accounts {
				if _, ok := makers[acc]; !ok {
					makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
				}
			}
			var out any
			roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("occupation query owner mismatch")
				}
				need, er := gameplay.WarAssaultParticipants(rs[world])
				if er != nil {
					return er
				}
				for _, acc := range need {
					if rs[acc] == nil {
						return gameplay.ErrUnionParticipants
					}
				}
				if er := m.Context.Engine.WarWorldClockSync(rs[world], rs); er != nil {
					return er
				}
				if er := m.Context.Engine.Sync(r); er != nil {
					return er
				}
				if op == "getFightAward" {
					out, er = m.Context.Engine.WarGetFightAward(rs[world], r)
				} else {
					out, er = m.Context.Engine.WarRecords(rs[world], r)
				}
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
