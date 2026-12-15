package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyExplore(reg *message.Registry) {
	m.registerChaosJourneyExploreWorld(reg, unionAccount)
}
func (m *Module) registerChaosJourneyExploreWorld(reg *message.Registry, world string) {
	for _, op := range []string{"enter", "leave", "explore", "executeEvent"} {
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "explore" {
				keys = append(keys, "useCnt", "maxWonderTid", "energyNum")
			}
			if op == "executeEvent" {
				keys = append(keys, "energyNum")
			}
			obj, err := egyptRequest(q, keys...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos journey request")}, nil
			}
			if err != nil {
				return bad()
			}
			nums := map[string]int64{}
			for _, key := range keys {
				n, ok := message.Integer(obj[key])
				if !ok || n < 0 || n > 9007199254740991 {
					return bad()
				}
				nums[key] = n
			}
			var out any
			var notices []gameplay.ChaosJourneyPVPNotice
			index, err := m.Context.Store.LoadOrCreate(chaosJourneyPresenceAccount, func() *storage.Role {
				return &storage.Role{ID: 9000000000818, Account: chaosJourneyPresenceAccount, Attributes: map[string]any{}}
			})
			if err != nil {
				return message.Result{}, err
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			targetAccount, err := m.Context.Engine.ChaosPVPTarget(index, actor, op)
			if err != nil {
				return message.Result{}, err
			}
			inits := map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, chaosJourneyPresenceAccount: func() *storage.Role {
				return &storage.Role{ID: 9000000000818, Account: chaosJourneyPresenceAccount, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			if targetAccount != "" && targetAccount != s.Account && targetAccount != world && targetAccount != chaosJourneyPresenceAccount {
				inits[targetAccount] = func() *storage.Role { return &storage.Role{Account: targetAccount, Attributes: map[string]any{}} }
			}
			rs, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("chaos journey role mismatch")
				}
				var er error
				out, notices, er = m.Context.Engine.ChaosExplorePVP(rs[world], rs[chaosJourneyPresenceAccount], actor, rs[targetAccount], op, nums["activityId"], nums["useCnt"], nums["maxWonderTid"], nums["energyNum"])
				if er != nil {
					return er
				}
				return m.Context.Engine.ChaosJourneyProjectPresence(rs[chaosJourneyPresenceAccount], rs[s.Account], out)
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			for _, notice := range notices {
				m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.Push.Kind, Data: notice.Push})
				m.Context.MarkChanged(notice.Account)
			}
			if op == "enter" {
				s.ChaosExploreActivity = 818
			} else if op == "leave" {
				s.ChaosExploreActivity = 0
			}
			changes, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changes}}, nil
		})
	}
}
