package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMajorPowersEntry(reg *message.Registry) {
	m.registerMajorPowersEntryWorld(reg, "")
}
func (m *Module) registerMajorPowersEntryWorld(reg *message.Registry, namespace string) {
	m.registerMajorRelationsWorld(reg, namespace)
	m.registerMajorDailyWorld(reg, namespace)
	m.registerMajorDecreesWorld(reg, namespace)
	oldPoll := reg.PollPushes
	reg.PollPushes = func(s *message.Session) ([]proto.Push, error) {
		out := []proto.Push{}
		if oldPoll != nil {
			var err error
			out, err = oldPoll(s)
			if err != nil {
				return nil, err
			}
		}
		if s.MajorView == nil {
			return out, nil
		}
		if !s.Authenticated || (s.CheckAuth != nil && !s.CheckAuth()) {
			s.MajorView = nil
			return out, nil
		}
		r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return nil, err
		}
		if r.ID != s.RoleID || r.Account != s.Account || gameplay.Get(r, gameplay.Key(2004, 5888)) == 0 {
			s.MajorView = nil
			return out, nil
		}
		logs, err := gameplay.MajorLogs(r)
		if err != nil {
			return nil, err
		}
		server := gameplay.Get(r, 1061)
		out = append(out, s.MajorDiff(server, logs)...)
		worldAccount := namespace
		if worldAccount == "" {
			worldAccount = gameplay.MajorBoardAccount(server)
		}
		w, err := m.Context.Store.LoadOrCreate(worldAccount, func() *storage.Role {
			return &storage.Role{ID: 9000000000588, Account: worldAccount, Attributes: map[string]any{}}
		})
		if err != nil {
			return nil, err
		}
		p, err := gameplay.MajorRelationProjection(w, r)
		if gameplay.IsRefusal(err) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		out = append(out, s.MajorRelationDiff(server, p)...)
		decrees, err := gameplay.MajorDecreeList(w, r, m.Context.Engine.Sec())
		if err != nil {
			return nil, err
		}
		return append(out, s.MajorDecreeDiff(server, decrees)...), nil
	}
	for _, op := range []string{"load", "battle", "kiss"} {
		reg.Register("majorPowers", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if op == "kiss" && q.Data == nil {
				obj, err = map[string]any{}, nil
			}
			if err != nil {
				return refuse("invalid major arguments")
			}
			var index, other int64
			if op == "load" {
				if len(obj) != 5 {
					return refuse("invalid major load fields")
				}
				if _, exists := obj["visitId"]; !exists {
					return refuse("missing major visitor field")
				}
				for _, key := range []string{"seat", "data", "servers", "decrees"} {
					if _, ok := obj[key].(bool); !ok {
						return refuse("invalid major selection")
					}
				}
				if obj["visitId"] != nil {
					var ok bool
					other, ok = message.Integer(obj["visitId"])
					if !ok || other <= 0 {
						return refuse("invalid major visitor")
					}
				}
			} else if op == "kiss" {
				if len(obj) != 0 {
					return refuse("unexpected major kiss arguments")
				}
			} else {
				var a, b bool
				index, a = message.Integer(obj["index"])
				other, b = message.Integer(obj["target"])
				if v, exists := obj["target"]; exists && v == nil {
					other, b = 0, true
				}
				if !a || !b || len(obj) != 2 || index < 1 || index > 10 || other < 0 {
					return refuse("invalid major battle")
				}
			}
			for attempt := 0; attempt < 3; attempt++ {
				actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if er != nil {
					return message.Result{}, er
				}
				server := gameplay.Get(actor, 1061)
				account := namespace
				if account == "" {
					account = gameplay.MajorBoardAccount(server)
				}
				init := func() *storage.Role {
					return &storage.Role{ID: 9000000000588, Account: account, Attributes: map[string]any{}}
				}
				world, er := m.Context.Store.LoadOrCreate(account, init)
				if er != nil {
					return message.Result{}, er
				}
				ids, er := gameplay.MajorRequiredIDs(world, server, s.RoleID, other)
				if er != nil {
					return message.Result{}, er
				}
				actual, er := m.majorRolesByID(ids)
				if er != nil {
					return message.Result{}, er
				}
				inits := map[string]func() *storage.Role{account: init, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, r := range actual {
					a := r.Account
					if _, ok := inits[a]; !ok {
						inits[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
					}
				}
				var data any
				if len(inits) > 128 {
					return refuse("major atomic participant capacity exceeded")
				}
				var dt []any
				changed := []string{}
				_, er = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
					a := rs[s.Account]
					if a.ID != s.RoleID || a.Account != s.Account || gameplay.Get(a, 1061) != server {
						return gameplay.Deny("major actor ownership changed")
					}
					needed, err := gameplay.MajorRequiredIDs(rs[account], server, a.ID, other)
					if err != nil {
						return err
					}
					roles := map[int64]*storage.Role{a.ID: a}
					hinted := map[int64]bool{}
					for _, id := range ids {
						hinted[id] = true
					}
					for _, id := range needed {
						if !hinted[id] {
							return gameplay.ErrUnionParticipants
						}
					}
					for _, id := range needed {
						if id == a.ID {
							continue
						}
						r := actual[id]
						if r == nil {
							return gameplay.Deny("major participant unavailable")
						}
						locked := rs[r.Account]
						if locked == nil || locked.ID != id || locked.Account != r.Account {
							return gameplay.ErrUnionParticipants
						}
						roles[id] = locked
					}
					data, err = m.Context.Engine.MajorPowersEntry(rs[account], a, roles, op, index, other)
					if err != nil {
						return err
					}
					dt, err = a.Snapshot()
					if op == "kiss" {
						changed = append(changed, a.Account)
					}
					if op == "battle" {
						for _, r := range roles {
							changed = append(changed, r.Account)
						}
					}
					return err
				})
				if errors.Is(er, gameplay.ErrUnionParticipants) {
					continue
				}
				if gameplay.IsRefusal(er) {
					return refuse(er.Error())
				}
				if er != nil {
					return message.Result{}, er
				}
				for _, a := range changed {
					m.Context.MarkChanged(a)
				}
				result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
				if op == "load" {
					body := data.(map[string]any)
					p := body["data"].(map[string]any)
					logs, _ := p["battleLogs"].([]any)
					s.MajorLoaded(server, logs)
					s.MajorRelationsLoaded(p)
					decrees, _ := body["decrees"].([]any)
					s.MajorDecreesLoaded(decrees)
					key, _ := body["dailyKey"].(string)
					s.MajorDailyLoaded(key)
					delete(body, "dailyKey")
				}
				if op == "battle" {
					body := data.(map[string]any)
					logs, _ := body["logList"].([]any)
					delete(body, "logList")
					result.BeforeResponse = s.MajorDiff(server, logs)
				}
				return result, nil
			}
			return refuse("major participants changed; retry")
		})
	}
}
