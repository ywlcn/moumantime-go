package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCities(reg *message.Registry, world string) {
	reg.Register("chaosJourney", "cityWarCityList", func(s *message.Session, q proto.Request) (message.Result, error) {
		keys := []string{"activityId", "tier", "groupId"}
		obj, er := egyptRequest(q, keys...)
		v := map[string]int64{}
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos cities request")}, nil
		}
		if er != nil {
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
		_, er = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			r := rs[s.Account]
			if r.ID != s.RoleID {
				return gameplay.Deny("chaos role mismatch")
			}
			var err error
			out, err = m.Context.Engine.ChaosJourneyCityList(rs[world], r, v["activityId"], v["tier"], v["groupId"])
			return err
		})
		if gameplay.IsRefusal(er) {
			return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
		}
		if er != nil {
			return message.Result{}, er
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
