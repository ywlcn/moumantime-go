package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarAbandon(reg *message.Registry, world string) {
	for _, op := range []string{"deleteCity"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{}
			if op == "deleteCity" {
				fields = []string{"tid"}
			}
			obj, err := egyptRequest(q, fields...)
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if err != nil {
				return bad("invalid war inspection")
			}
			args := gameconfig.Row{}
			for _, k := range fields {
				n, ok := message.Integer(obj[k])
				if !ok || n <= 0 || n > 9007199254740991 {
					return bad("invalid inspection id")
				}
				args[k] = n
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
				out, er = m.Context.Engine.WarDeleteCity(roles[world], actor, roles, args.N("tid"))
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			unions, er := gameplay.ReadUnions(roles[world])
			if er != nil {
				return message.Result{}, er
			}
			g := unions.ForRole(s.RoleID)
			for _, acc := range accounts {
				m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090107, Data: []any{map[string]any{"cityTid": args.N("tid"), "unionId": int64(0)}}})
				m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090114, Data: []any{map[string]any{"cityTid": args.N("tid"), "fromUnion": g.ID, "targetUnion": int64(0), "abandonOperatorId": s.RoleID}}})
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
