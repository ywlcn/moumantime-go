package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerUnionAreaWarBuild(reg *message.Registry, world string) {
	reg.Register("unionareawar", "stronghold_build", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId", "params")
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid territory construction")}, nil
		}
		id, ok := message.Integer(obj["activityId"])
		raw, valid := obj["params"].([]any)
		params := []gameplay.UnionAreaWarBuildParam{}
		if !ok || !valid || len(raw) < 1 || len(raw) > 5 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid territory construction")}, nil
		}
		for _, v := range raw {
			row, er := message.Object(v)
			if er != nil || len(row) != 4 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid territory construction row")}, nil
			}
			ns := []int64{}
			for _, k := range []string{"id", "count", "propCount", "age"} {
				n, good := message.Integer(row[k])
				if !good || n < 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid territory construction number")}, nil
				}
				ns = append(ns, n)
			}
			params = append(params, gameplay.UnionAreaWarBuildParam{ID: ns[0], Count: ns[1], PropCount: ns[2], Age: ns[3]})
		}
		return m.unionAreaWarBuildTransaction(s, q, world, id, params, 0, 0)
	})
}
func (m *Module) unionAreaWarBuildTransaction(s *message.Session, q proto.Request, world string, id int64, params []gameplay.UnionAreaWarBuildParam, kind, partition int64) (message.Result, error) {
	maker := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	for attempt := 0; attempt < 3; attempt++ {
		shared, err := m.Context.Store.LoadOrCreate(world, maker)
		if err != nil {
			return message.Result{}, err
		}
		accounts, err := gameplay.UnionAreaWarAccounts(shared)
		if err != nil {
			return message.Result{}, err
		}
		makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
		for _, a := range accounts {
			makers[a] = func() *storage.Role { return m.Context.Initialize(a) }
		}
		var out any
		committed, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("territory owner mismatch")
			}
			var er error
			if params == nil {
				out, er = m.Context.Engine.UnionAreaWarDonateRank(rs[world], rs[s.Account], rs, kind, partition)
			} else {
				out, er = m.Context.Engine.UnionAreaWarBuild(rs[world], rs[s.Account], rs, id, params)
			}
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
		dt, err := committed[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "territory participants changed; retry request")}, nil
}
