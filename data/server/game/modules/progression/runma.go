package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerRunMa(reg *message.Registry) {
	for _, op := range []string{"getInfoList", "ageUp"} {
		module := "runMa"
		if op == "ageUp" {
			module = "leader"
		}
		reg.Register(module, op, func(s *message.Session, q proto.Request) (message.Result, error) {
			var after int64
			if op == "getInfoList" {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 1 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid announcement query")}, nil
				}
				var ok bool
				after, ok = message.Integer(obj["startIdx"])
				if !ok || after < 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid announcement cursor")}, nil
				}
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			scope, err := m.Context.Engine.ChatScope(actor, "6-")
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			var data any = map[string]any{}
			var activities []any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				e := m.Context.Engine
				if r.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				current, err := e.ChatScope(r, "6-")
				if err != nil {
					return err
				}
				if current != scope {
					return gameplay.Deny("server changed")
				}
				if op == "getInfoList" {
					list, last, err := e.RunMaList(rs[scope], after)
					if err != nil {
						return err
					}
					data = list
					r.Set(12061, last)
					return nil
				}
				if err = e.Sync(r); err != nil {
					return err
				}
				observed := map[string]any{}
				for k, v := range r.Attributes {
					observed[k] = v
				}
				previous := gameplay.Get(r, 1007)
				if err = e.AgeUp(r); err != nil {
					return err
				}
				if err = e.RunMaAge(rs[scope], r, previous); err != nil {
					return err
				}
				if err = e.Sync(r); err != nil {
					return err
				}
				if err = e.ObserveActivities(r, observed); err != nil {
					return err
				}
				activities = e.ActivityConditions(r)
				return nil
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			out := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
			if len(activities) > 0 {
				out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": activities}})
			}
			return out, nil
		})
	}
}
