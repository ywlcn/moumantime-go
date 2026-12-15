package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyHelp(reg *message.Registry, world string) {
	for _, op := range []string{"eventAction", "helpList", "helpAssist", "helpClaim"} {
		op := op
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "eventAction" {
				fields = append(fields, "action")
			}
			if op == "helpAssist" {
				fields = append(fields, "ownerId", "createTime")
			}
			if op == "helpClaim" {
				fields = append(fields, "createTime")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos help request")}, nil
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			nums := map[string]int64{}
			for _, k := range fields {
				v, ok := message.Integer(obj[k])
				if !ok || v < 0 || v > 9007199254740991 {
					return bad()
				}
				nums[k] = v
			}
			if nums["activityId"] != 818 {
				return bad()
			}
			initWorld := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			initial := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, chaosJourneyPresenceAccount: func() *storage.Role {
				return &storage.Role{ID: 9000000000818, Account: chaosJourneyPresenceAccount, Attributes: map[string]any{}}
			}}
			retry := errors.New("chaos help owner changed")
			for attempt := 0; attempt < 8; attempt++ {
				ownerAccount := ""
				if op == "helpAssist" {
					_, err = m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
						if rs[s.Account].ID != s.RoleID {
							return gameplay.Deny("role mismatch")
						}
						var er error
						ownerAccount, er = m.Context.Engine.ChaosHelpOwner(rs[world], rs[s.Account], nums["ownerId"], nums["createTime"])
						return er
					})
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					if err != nil {
						return message.Result{}, err
					}
				}
				makers := map[string]func() *storage.Role{}
				for a, f := range initial {
					makers[a] = f
				}
				if ownerAccount != "" {
					makers[ownerAccount] = func() *storage.Role { return &storage.Role{Account: ownerAccount, Attributes: map[string]any{}} }
				}
				var out any
				rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					r := rs[s.Account]
					if r.ID != s.RoleID {
						return gameplay.Deny("role mismatch")
					}
					if op == "helpAssist" {
						a, er := m.Context.Engine.ChaosHelpOwner(rs[world], r, nums["ownerId"], nums["createTime"])
						if er != nil {
							return er
						}
						if a != ownerAccount {
							return retry
						}
						if rs[a].ID != nums["ownerId"] || rs[a].Account != a {
							return gameplay.Deny("help owner missing")
						}
					}
					var er error
					out, er = m.Context.Engine.ChaosHelp(rs[world], r, rs[ownerAccount], op, 818, nums["action"], nums["createTime"])
					if er != nil {
						return er
					}
					return m.Context.Engine.ChaosJourneyProjectPresence(rs[chaosJourneyPresenceAccount], r, out)
				})
				if errors.Is(err, retry) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				if err != nil {
					return message.Result{}, err
				}
				changes, err := rs[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				if op == "helpAssist" {
					m.Context.MarkChanged(ownerAccount)
					if p := m.Context.Engine.ChaosHelpNotice(world, rs[ownerAccount], rs[world]); p != nil {
						m.Context.Enqueue(ownerAccount, proto.Push{Sequence: -3, OpCode: 2700077, Data: p})
					}
				}
				if op != "helpList" {
					m.Context.MarkChanged(s.Account)
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changes}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "help changed; retry")}, nil
		})
	}
}
