package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyExchange(reg *message.Registry, world string) {
	for _, op := range []string{"exchangeList", "exchangePublish", "exchangeComplete", "exchangeClaim", "exchangeCancel"} {
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "exchangePublish" {
				keys = append(keys, "offerItemId", "wantItemId")
			}
			if op == "exchangeComplete" {
				keys = append(keys, "ownerId", "publishTime", "wantItemId")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos exchange request")}, nil
			}
			obj, err := egyptRequest(q, keys...)
			if err != nil {
				return bad()
			}
			nums := map[string]int64{}
			for _, k := range keys {
				v, ok := message.Integer(obj[k])
				if !ok || v <= 0 || v > 9007199254740991 {
					return bad()
				}
				nums[k] = v
			}
			var out any
			var recipients map[string]int64
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("chaos exchange role mismatch")
				}
				var er error
				if op != "exchangeList" {
					recipients, er = gameplay.ChaosExchangeRecipients(rs[world], actor, nums["ownerId"])
					if er != nil {
						return er
					}
				}
				out, er = m.Context.Engine.ChaosExchange(rs[world], actor, op, nums["activityId"], nums["offerItemId"], nums["wantItemId"], nums["ownerId"], nums["publishTime"])
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: out}
			if op != "exchangeList" {
				response.Changed, err = rs[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				m.Context.MarkChanged(s.Account)
				for account, id := range recipients {
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2700076, Data: &gameplay.ChaosExchangePush{World: world, Account: account, RoleID: id, Engine: m.Context.Engine}})
				}
			}
			return message.Result{Response: response}, nil
		})
	}
}
