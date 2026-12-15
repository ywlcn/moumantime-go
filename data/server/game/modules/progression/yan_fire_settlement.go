package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireSettlement(reg *message.Registry) {
	m.registerYanFireSettlementWorld(reg, unionAccount)
}
func (m *Module) registerYanFireSettlementWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getJobList", "getJobAppointList", "appointJob", "worship", "normalWorship", "collectReward", "getLittleReward"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire settlement arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad()
			}
			id, ok := integer(obj["activityId"])
			if !ok || id != 813 {
				return bad()
			}
			args := gameplay.YanFireSettlementArgs{ActivityID: id, Names: map[int64]string{}}
			fields := 1
			switch op {
			case "appointJob":
				fields = 3
				args.Job, ok = integer(obj["job"])
				if !ok {
					return bad()
				}
				args.RoleID, ok = integer(obj["roleId"])
				if !ok {
					return bad()
				}
			case "getJobAppointList":
				args.All, ok = obj["all"].(bool)
				if !ok {
					return bad()
				}
				args.SameCamp, ok = obj["sameCamp"].(bool)
				if !ok {
					return bad()
				}
				fields = 3
				if v, exists := obj["findUnionId"]; exists {
					fields++
					if v != nil {
						n, valid := message.Integer(v)
						if !valid || n < 0 || n > 9007199254740991 {
							return bad()
						}
						args.UnionID = n
					}
				}
				if v, exists := obj["findText"]; exists {
					fields++
					if v != nil {
						args.Find, ok = v.(string)
						if !ok || len([]rune(args.Find)) > 100 {
							return bad()
						}
					}
				}
			}
			if len(obj) != fields {
				return bad()
			}
			shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			})
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.YanFireSettlementAccounts(shared)
			if err != nil {
				return message.Result{}, err
			}
			initial := map[string]func() *storage.Role{world: func() *storage.Role { return shared }, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			target := ""
			if op == "appointJob" {
				target = accounts[args.RoleID]
				if target == "" {
					return bad()
				}
				initial[target] = func() *storage.Role { return m.Context.Initialize(target) }
			}
			if op == "getJobAppointList" && args.Find != "" {
				for id, account := range accounts {
					r, err := m.Context.Store.LoadOrCreate(account, func() *storage.Role { return m.Context.Initialize(account) })
					if err != nil {
						return message.Result{}, err
					}
					if r.ID == id {
						args.Names[id], _ = r.Attributes["7001"].(string)
					}
				}
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(initial, func(r map[string]*storage.Role) error {
				actor := r[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				data, err = m.Context.Engine.YanFireSettlementCommand(r[world], actor, op, args)
				if err != nil {
					return err
				}
				if target != "" {
					if r[target].ID != args.RoleID {
						return gameplay.Deny("office target ownership mismatch")
					}
					if err = m.Context.Engine.YanFireSettlementProject(r[world], r[target]); err != nil {
						return err
					}
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			if target != "" {
				m.Context.MarkChanged(target)
			}
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
