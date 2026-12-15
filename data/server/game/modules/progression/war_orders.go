package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarOrders(reg *message.Registry, world string) {
	for _, op := range []string{"declare", "cancelPreDeclare", "autoFight", "autoDefend"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"soldierType", op}
			if op == "declare" {
				fields = []string{"startCity", "targetCity"}
			}
			if op == "cancelPreDeclare" {
				fields = []string{"cityTid"}
			}
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("war actor required")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad("invalid war order fields")
			}
			args := gameconfig.Row{}
			for _, k := range fields {
				if k == "autoFight" || k == "autoDefend" {
					v, ok := obj[k].(bool)
					if !ok {
						return bad("invalid automatic switch")
					}
					args[k] = v
				} else {
					v, ok := message.Integer(obj[k])
					if !ok || v <= 0 || v > 9007199254740991 {
						return bad("invalid war order number")
					}
					args[k] = v
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired war order sequence")
			}
			initial := func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
			}
			shared, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.WarIntelParticipants(shared)
			if err != nil {
				return message.Result{}, err
			}
			inits := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, a := range accounts {
				inits[a] = func() *storage.Role { return m.Context.Initialize(a) }
			}
			var out any
			roles, err := m.Context.Store.TransactionMany(inits, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("war inspection owner mismatch")
				}
				if er := m.Context.Engine.WarWorldClockSync(roles[world], roles); er != nil {
					return er
				}
				need, er := gameplay.WarIntelParticipants(roles[world])
				if er != nil {
					return er
				}
				for _, a := range need {
					if roles[a] == nil {
						return gameplay.ErrUnionParticipants
					}
					if er = m.Context.Engine.Sync(roles[a]); er != nil {
						return er
					}
				}
				out, er = m.Context.Engine.LimitedReceipt(actor, nonce, q.Sequence, "war."+op, args, func(clone *storage.Role) (any, error) {
					view := map[string]*storage.Role{}
					for k, v := range roles {
						view[k] = v
					}
					view[s.Account] = clone
					return m.Context.Engine.WarOrderCommand(roles[world], clone, view, op, args)
				})
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			cars := &gameplay.WarOrderPush{World: world, Round: gameplay.Get(roles[s.Account], 63041)}
			for _, acc := range accounts {
				m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090106, Data: cars})
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			for a := range roles {
				if a != world {
					m.Context.MarkChanged(a)
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
