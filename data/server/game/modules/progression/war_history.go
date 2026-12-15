package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarHistory(reg *message.Registry, world string) {
	reg.Register("war", "getCityFirstOccupyInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "tid")
		bad := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		if err != nil {
			return bad("invalid first occupation request")
		}
		city, ok := message.Integer(obj["tid"])
		if !ok || city <= 0 || city > 9007199254740991 {
			return bad("invalid city")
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
			out, er = m.Context.Engine.WarCityFirstOccupyInfo(rs[world], r, city)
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
