package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const unionNamesAccount = "\x00system/union-role-names"

func unionNamesInitial() *storage.Role {
	return &storage.Role{ID: 9000000000013, Account: unionNamesAccount, Attributes: map[string]any{}}
}
func (m *Module) registerUnionMetadata(reg *message.Registry) {
	for _, op := range []string{"getSameNameList", "localCache", "rename"} {
		reg.Register("union", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid union metadata request")}, nil
				}
			}
			if op != "rename" && len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected union metadata arguments")}, nil
			}
			prefix, name := "", ""
			if op == "rename" {
				var a, b bool
				prefix, a = obj["prefix"].(string)
				name, b = obj["name"].(string)
				if !a || !b || len(obj) != 2 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid union rename request")}, nil
				}
			}
			var known []*storage.Role
			var nameServer int64
			if op == "rename" {
				actors, err := m.Context.Store.RolesByAccount([]string{s.Account})
				if err != nil {
					return message.Result{}, err
				}
				actor := actors[s.Account]
				if actor == nil || actor.ID != s.RoleID {
					return message.Result{Response: proto.Refuse(q.Sequence, "role ownership mismatch")}, nil
				}
				nameServer = gameplay.Get(actor, 1061)
				known, err = m.Context.Store.RoleNameConflict(nameServer, prefix+name, s.RoleID)
				if err != nil {
					return message.Result{}, err
				}
			}
			for attempt := 0; attempt < 3; attempt++ {
				shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
				if err != nil {
					return message.Result{}, err
				}
				accounts, err := gameplay.UnionParticipants(shared, s.RoleID, 0, 0)
				if err != nil {
					return message.Result{}, err
				}
				init := map[string]func() *storage.Role{unionAccount: unionInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, account := range accounts {
					account := account
					init[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
				if op == "rename" {
					init[unionNamesAccount] = unionNamesInitial
				}
				var data any
				roles, err := m.Context.Store.TransactionMany(init, func(roles map[string]*storage.Role) error {
					actor := roles[s.Account]
					if actor.ID != s.RoleID {
						return gameplay.Deny("role ownership mismatch")
					}
					if err := m.Context.Engine.ProjectUnionMetadata(roles[unionAccount], roles); err != nil {
						return err
					}
					var err error
					switch op {
					case "rename":
						if gameplay.Get(actor, 1061) != nameServer {
							return gameplay.Deny("role server changed; retry")
						}
						err = m.Context.Engine.UnionRenameMember(roles[unionAccount], actor, roles, prefix, name, known, roles[unionNamesAccount])
						data = map[string]any{}
					case "getSameNameList":
						data, err = m.Context.Engine.UnionSameNameList(roles[unionAccount], actor, roles)
					default:
						data, err = m.Context.Engine.UnionMetadataCache(roles[unionAccount], actor)
					}
					if err != nil {
						return err
					}
					for account, r := range roles {
						if account == unionAccount || account == unionNamesAccount {
							continue
						}
						if err := m.Context.Engine.Sync(r); err != nil {
							return err
						}
					}
					return nil
				})
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					continue
				}
				if err != nil {
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					return message.Result{}, err
				}
				for account := range roles {
					if account != unionAccount && account != unionNamesAccount {
						m.Context.MarkChanged(account)
					}
				}
				dt, err := roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "union changed; retry metadata request")}, nil
		})
	}
}
