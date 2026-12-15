package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireGifts(reg *message.Registry) {
	m.registerYanFireGiftsWorld(reg, unionAccount)
}
func (m *Module) registerYanFireGiftsWorld(reg *message.Registry, world string) {
	for _, op := range []string{"plotInfo", "sendPlot", "sendPlotRecord", "getSendPlotReward", "getBoxReward"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire gift arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }

			obj, err := message.Object(q.Data)
			if err != nil {
				return bad()
			}
			id, ok := integer(obj["activityId"])
			if !ok {
				return bad()
			}
			var item, count int64
			claimID := ""
			n := 1
			if op == "sendPlot" {
				n = 3
				item, ok = integer(obj["plotId"])
				if !ok {
					return bad()
				}
				count, ok = integer(obj["sendNum"])
				if !ok || count > 100 {
					return bad()
				}
			}
			if op == "getSendPlotReward" {
				n = 2
				claimID, ok = obj["id"].(string)
				if !ok || claimID != "0" {
					return bad()
				}
			}
			if len(obj) != n {
				return bad()
			}

			if id != gameplay.YanFireActivityID {
				return bad()
			}
			var data any
			var before gameplay.YanFireBattleVersion
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				before, err = gameplay.YanFireBattleRevision(roles[world])
				if err != nil {
					return err
				}
				data, err = m.Context.Engine.YanFireGiftCommand(roles[world], actor, op, id, item, count, claimID)
				if err != nil {
					return err
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			pushes, err := m.yanFireCurrentPushes(roles[world], s, before)
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
