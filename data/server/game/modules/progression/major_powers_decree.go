package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMajorDecreesWorld(reg *message.Registry, namespace string) {
	for _, op := range []string{"publishDecree", "joinDecree", "getDecreeDetail", "getDecreeJoinerList", "claimDecreeReward"} {
		reg.Register("majorPowers", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var er error
				obj, er = message.Object(q.Data)
				if er != nil {
					return refuse("invalid decree arguments")
				}
			}
			var index, page, size int64
			if op == "publishDecree" {
				if len(obj) != 0 {
					return refuse("unexpected publish arguments")
				}
			} else {
				var ok bool
				index, ok = message.Integer(obj["index"])
				if !ok || index <= 0 {
					return refuse("invalid decree index")
				}
				if op == "getDecreeJoinerList" {
					page, ok = message.Integer(obj["page"])
					if !ok || page < 1 || page > 100000 {
						return refuse("invalid decree page")
					}
					size, ok = message.Integer(obj["size"])
					if !ok || size < 1 || size > 60 || len(obj) != 3 {
						return refuse("invalid decree page size")
					}
				} else if len(obj) != 1 {
					return refuse("unexpected decree arguments")
				}
			}
			for attempt := 0; attempt < 3; attempt++ {
				actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if err != nil {
					return message.Result{}, err
				}
				server := gameplay.Get(actor, 1061)
				account := namespace
				if account == "" {
					account = gameplay.MajorBoardAccount(server)
				}
				initWorld := func() *storage.Role {
					return &storage.Role{ID: 9000000000588, Account: account, Attributes: map[string]any{}}
				}
				world, err := m.Context.Store.LoadOrCreate(account, initWorld)
				if err != nil {
					return message.Result{}, err
				}
				publisher, err := gameplay.MajorDecreePublisher(world, index)
				if err != nil {
					return message.Result{}, err
				}
				ids, err := gameplay.MajorRequiredIDs(world, server, s.RoleID, publisher)
				if err != nil {
					return message.Result{}, err
				}
				actual, err := m.majorRolesByID(ids)
				if err != nil {
					return message.Result{}, err
				}
				inits := map[string]func() *storage.Role{account: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, r := range actual {
					a := r.Account
					if _, ok := inits[a]; !ok {
						inits[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
					}
				}
				if len(inits) > 128 {
					return refuse("decree participant capacity exceeded")
				}
				var data any
				var dt []any
				var decrees []any
				_, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
					a := rs[s.Account]
					if a.ID != s.RoleID || a.Account != s.Account || gameplay.Get(a, 1061) != server {
						return gameplay.Deny("decree actor changed")
					}
					pub, er := gameplay.MajorDecreePublisher(rs[account], index)
					if er != nil {
						return er
					}
					if pub != publisher {
						return gameplay.ErrUnionParticipants
					}
					needed, er := gameplay.MajorRequiredIDs(rs[account], server, a.ID, pub)
					if er != nil {
						return er
					}
					roles := map[int64]*storage.Role{a.ID: a}
					for _, id := range needed {
						if id == a.ID {
							continue
						}
						prev := actual[id]
						if prev == nil {
							return gameplay.ErrUnionParticipants
						}
						r := rs[prev.Account]
						if r == nil || r.ID != id || r.Account != prev.Account {
							return gameplay.ErrUnionParticipants
						}
						roles[id] = r
					}
					data, er = m.Context.Engine.MajorDecreeAction(rs[account], a, roles, op, index, page, size)
					if er != nil {
						return er
					}
					dt, er = a.Snapshot()
					if er != nil {
						return er
					}
					decrees, er = gameplay.MajorDecreeList(rs[account], a, m.Context.Engine.Sec())
					return er
				})
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return refuse(err.Error())
				}
				if err != nil {
					return message.Result{}, err
				}
				m.Context.MarkChanged(s.Account)
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}, BeforeResponse: s.MajorDecreeDiff(server, decrees)}, nil
			}
			return refuse("decree participants changed; retry")
		})
	}
}
