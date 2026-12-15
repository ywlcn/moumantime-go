package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCityInfo(reg *message.Registry, world string) {
	for _, op := range []string{"cityWarInfo"} {
		op := op
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "cityWarInfo" {
				keys = append(keys, "cityWarEnergy")
			}
			obj, err := egyptRequest(q, keys...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos city info request")}, nil
			}
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok || activity != 818 {
				return bad()
			}
			id := int64(0)
			if op == "cityWarInfo" {
				id, ok = message.Integer(obj["cityWarEnergy"])
				if !ok || id != 0 {
					return bad()
				}
			}
			var out any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("chaos city info role mismatch")
				}
				var er error
				out, er = m.Context.Engine.ChaosJourneyCityView(rs[world], rs[s.Account], activity, id)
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
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
