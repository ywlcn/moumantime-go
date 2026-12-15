package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerUnionAreaWarReports(reg *message.Registry, world string) {
	for _, op := range []string{"report", "report_detail", "member_list", "group_count", "unionTopInfo", "stronghold_list_update"} {
		reg.Register("unionareawar", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "report" || op == "report_detail" {
				keys = append(keys, "unionId", "type")
			}
			if op == "member_list" {
				keys = append(keys, "unionId")
			}
			if op == "stronghold_list_update" {
				keys = append(keys, "groupId", "rankId")
			}
			obj, err := egyptRequest(q, keys...)
			args := gameconfig.Row{}
			if err == nil {
				for _, key := range keys {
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
				_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("territory owner mismatch")
					}
					var er error
					out, er = m.Context.Engine.UnionAreaWarReports(rs[world], rs[s.Account], rs, op, args)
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
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "territory participants changed; retry request")}, nil
		})
	}
}
