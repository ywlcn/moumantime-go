package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMajorHelper(reg *message.Registry, warWorld string) {
	m.registerMajorHelperWorld(reg, warWorld, "")
}
func (m *Module) registerMajorHelperWorld(reg *message.Registry, warWorld, majorNamespace string) {
	reg.Register("majorPowers", "claimHelperReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid helper claim")}, nil
			}
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.MajorHelperClaim(r) })
	})
	for _, op := range []string{"getMasterBestTeam", "beatCollect"} {
		reg.Register("warGrab", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj := map[string]any{}
			var err error
			if q.Data != nil {
				obj, err = message.Object(q.Data)
				if err != nil {
					return bad("invalid helper arguments")
				}
			}
			args := gameconfig.Row{}
			if op == "getMasterBestTeam" {
				if len(obj) != 0 {
					return bad("invalid helper query")
				}
			} else {
				if len(obj) != 4 {
					return bad("invalid helper battle fields")
				}
				for _, key := range []string{"resId", "cityTid", "enemyId", "masterId"} {
					n, ok := message.Integer(obj[key])
					if !ok || n <= 0 || n > 9007199254740991 {
						return bad("invalid helper battle identifier")
					}
					args[key] = n
				}
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			if actor.ID != s.RoleID || actor.Account != s.Account {
				return bad("helper actor identity changed")
			}
			server := gameplay.Get(actor, 1061)
			majorWorld := majorNamespace
			if majorWorld == "" {
				majorWorld = gameplay.MajorBoardAccount(server)
			}
			majorInit := func() *storage.Role {
				return &storage.Role{ID: 9000000000588, Account: majorWorld, Attributes: map[string]any{}}
			}
			major, err := m.Context.Store.LoadOrCreate(majorWorld, majorInit)
			if err != nil {
				return message.Result{}, err
			}
			mid, err := gameplay.MajorHelperMasterID(major, actor)
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			requested := []int64{mid}
			if op == "beatCollect" {
				requested = append(requested, args.N("enemyId"))
			}
			found, err := m.Context.Store.RolesByID(requested)
			if err != nil {
				return message.Result{}, err
			}
			master := found[mid]
			if master == nil {
				return bad("helper master missing")
			}
			inits := map[string]func() *storage.Role{majorWorld: majorInit, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			add := func(acc string) {
				if _, ok := inits[acc]; !ok {
					inits[acc] = func() *storage.Role { return &storage.Role{Account: acc, Attributes: map[string]any{}} }
				}
			}
			add(master.Account)
			if op == "beatCollect" {
				enemy := found[args.N("enemyId")]
				if enemy == nil {
					return bad("helper enemy missing")
				}
				add(enemy.Account)
				warInit := func() *storage.Role {
					return &storage.Role{ID: 9000000000611, Account: warWorld, Attributes: map[string]any{}}
				}
				inits[warWorld] = warInit
				public, er := m.Context.Store.LoadOrCreate(warWorld, warInit)
				if er != nil {
					return message.Result{}, er
				}
				for _, acc := range gameplay.WarPublicCollectParticipants(public) {
					add(acc)
				}
			}
			var out any
			var outcome gameplay.MajorHelperOutcome
			var changed []int64
			var notices map[string][]any
			var dt []any
			rs, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				a, ma := rs[s.Account], rs[master.Account]
				if a.ID != s.RoleID || a.Account != s.Account || gameplay.Get(a, 1061) != server || ma.ID != mid {
					return gameplay.Deny("helper participants changed")
				}
				var er error
				if op == "getMasterBestTeam" {
					out, er = m.Context.Engine.MajorHelperBest(rs[majorWorld], a, ma)
					return er
				}
				for _, acc := range gameplay.WarPublicCollectParticipants(rs[warWorld]) {
					if rs[acc] == nil {
						return gameplay.Deny("helper participants changed; retry")
					}
				}
				warRoles := make(map[string]*storage.Role, len(rs)-1)
				for acc, r := range rs {
					if acc != majorWorld {
						warRoles[acc] = r
					}
				}
				if er = m.Context.Engine.WarWorldClockSync(rs[warWorld], warRoles); er != nil {
					return er
				}
				for acc, r := range rs {
					if acc == warWorld || acc == majorWorld {
						continue
					}
					if er = m.Context.Engine.Sync(r); er != nil {
						return er
					}
					if er = m.Context.Engine.WarFoundationSync(r); er != nil {
						return er
					}
				}
				before, er := gameplay.WarPublicCollectState(rs[warWorld])
				if er != nil {
					return er
				}
				outcome, er = m.Context.Engine.MajorHelperBeat(rs[majorWorld], rs[warWorld], a, ma, rs, args)
				if er != nil {
					return er
				}
				out = outcome.Data
				changed, er = gameplay.WarPublicCollectChanges(rs[warWorld], before)
				if er != nil {
					return er
				}
				notices, er = gameplay.WarPublicCollectNotices(rs[warWorld])
				if er != nil {
					return er
				}
				for acc, r := range rs {
					if acc == warWorld || acc == majorWorld {
						continue
					}
					if er = m.Context.Engine.Sync(r); er != nil {
						return er
					}
				}
				dt, er = a.Snapshot()
				return er
			})
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			if op == "beatCollect" {
				for acc := range rs {
					if acc == warWorld || acc == majorWorld {
						continue
					}
					m.Context.MarkChanged(acc)
					if len(changed) > 0 {
						m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 800900551, Data: &gameplay.WarPublicCollectPush{World: warWorld, IDs: changed}})
					}
					m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090101, Data: &gameplay.WarPublicCollectTeamPush{World: warWorld}})
				}
				for acc, rows := range notices {
					for _, v := range rows {
						m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090108, Data: v})
					}
				}
				if outcome.Clear {
					m.Context.Enqueue(outcome.MasterAccount, proto.Push{Sequence: -3, OpCode: 588882005, Data: map[string]any{"clear": true}})
				}
				m.Context.Enqueue(outcome.MasterAccount, proto.Push{Sequence: -3, OpCode: 588882005, Data: map[string]any{"clear": false, "masterHelper": outcome.Row}})
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
