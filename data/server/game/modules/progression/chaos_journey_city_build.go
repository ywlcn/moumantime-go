package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCityBuild(reg *message.Registry, world string) {
	reg.Register("chaosJourney", "cityWarBuild", func(s *message.Session, q proto.Request) (message.Result, error) {
		keys := []string{"activityId", "buildType", "count", "addExp"}
		obj, err := egyptRequest(q, keys...)
		v := map[string]int64{}
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos city construction request")}, nil
		}
		if err != nil {
			return bad()
		}
		for _, k := range keys {
			n, ok := message.Integer(obj[k])
			if !ok {
				return bad()
			}
			v[k] = n
		}
		var out any
		rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			r := rs[s.Account]
			if r.ID != s.RoleID {
				return gameplay.Deny("chaos role mismatch")
			}
			var er error
			out, er = m.Context.Engine.ChaosJourneyCityBuild(rs[world], r, v["activityId"], v["buildType"], v["count"], v["addExp"])
			return er
		})
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		changed, err := rs[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		m.Context.MarkChanged(s.Account)
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	})
}
