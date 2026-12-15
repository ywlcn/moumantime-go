package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerUnionAreaWarDragon(reg *message.Registry, world string) {
	for _, op := range []string{"summon_dragon"} {
		reg.Register("unionareawar", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId", "targetUnionId"}
			obj, err := egyptRequest(q, keys...)
			args := gameconfig.Row{}
			if err == nil {
				for _, key := range keys {
					if key == "targetUnionId" && obj[key] == nil {
						args[key] = int64(0)
						continue
					}
					n, ok := message.Integer(obj[key])
					if !ok || n < 0 {
						err = gameplay.Deny("invalid territory number")
						break
					}
					args[key] = n
				}
			}
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid territory request")}, nil
			}
			nonce, stale, nonceErr := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if nonceErr != nil {
				return message.Result{}, nonceErr
			}
			mutating := true
			if mutating && stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired territory request")}, nil
			}
			maker := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			for attempt := 0; attempt < 3; attempt++ {
				shared, err := m.Context.Store.LoadOrCreate(world, maker)
				if err != nil {
					return message.Result{}, err
				}
				actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if err != nil {
					return message.Result{}, err
				}
				accounts, err := gameplay.UnionAreaWarDamageAccounts(shared, gameplay.Get(actor, 1061))
				if err != nil {
					return message.Result{}, err
				}
				makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, a := range accounts {
					makers[a] = func() *storage.Role { return m.Context.Initialize(a) }
				}
				var out any
				committed, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("territory owner mismatch")
					}
					var er error
					if mutating {
						out, er = m.Context.Engine.LimitedReceipt(rs[s.Account], nonce, q.Sequence, "unionareawar."+op, args, func(actor *storage.Role) (any, error) {
							return m.Context.Engine.UnionAreaWarDragon(rs[world], actor, rs, args)
						})
					} else {
						out, er = m.Context.Engine.UnionAreaWarDragon(rs[world], rs[s.Account], rs, args)
					}
					return er
				})
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				if err != nil {
					return message.Result{}, err
				}
				dt, err := committed[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "territory participants changed; retry request")}, nil
		})
	}
}
