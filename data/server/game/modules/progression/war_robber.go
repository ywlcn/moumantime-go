package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarRobber(reg *message.Registry, world string) {
	for _, op := range []string{"fightRobber", "sweepRobber", "settleRobber"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{}
			if op == "fightRobber" {
				fields = []string{"pathList", "soldierType", "targetRobber", "posTid", "count"}
			}
			if op == "sweepRobber" {
				fields = []string{"robberTid", "cityTid", "count"}
			}
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("robber actor required")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad("invalid robber fields")
			}
			args := gameconfig.Row{}
			for _, k := range fields {
				if k == "pathList" {
					list, ok := obj[k].([]any)
					if !ok || len(list) == 0 || len(list) > 200 {
						return bad("invalid robber path")
					}
					clean := []any{}
					for _, v := range list {
						n, ok := message.Integer(v)
						if !ok || n <= 0 || n > 9007199254740991 {
							return bad("invalid robber path id")
						}
						clean = append(clean, n)
					}
					args[k] = clean
				} else {
					n, ok := message.Integer(obj[k])
					if !ok || n <= 0 || n > 9007199254740991 {
						return bad("invalid robber number")
					}
					args[k] = n
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired robber sequence")
			}
			var notices []*gameplay.WarRobberResultPush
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
					return m.Context.Engine.WarRobber(roles[world], clone, op, args)
				})
				if er != nil {
					return er
				}
				notices, er = gameplay.WarRobberNotices(actor)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad(err.Error())
				}
				return message.Result{}, err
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
			teams, err := gameplay.WarRobberTeams(roles[s.Account])
			if err != nil {
				return message.Result{}, err
			}
			for _, n := range notices {
				m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: 80090108, Data: n})
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}, Pushes: []proto.Push{{Sequence: -3, OpCode: 80090101, Data: teams}}}, nil
		})
	}
}
