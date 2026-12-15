package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const seaUnionAccount = "\x00system/sea-union"

func seaUnionInitial() *storage.Role {
	return &storage.Role{ID: 9000000000309, Account: seaUnionAccount, Attributes: map[string]any{}}
}
func (m *Module) registerSeaUnion(reg *message.Registry) {
	for _, op := range []string{"getGoldenShipInfo", "goGoldFleet", "getGuard", "inviteGuard", "appointGuard", "acceptGuard", "refuseGuard", "cancelInviteGuard", "setFellowReward", "getUnionShipInfo", "appointCaptain", "apply", "donate", "getDonation", "getUnionReward", "getUnionTradeRecord", "getUnionBattleRecord", "refreshUnionShip", "stashUnionReward", "restoreUnionReward"} {
		reg.Register("seaTrade", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{}
			switch op {
			case "inviteGuard":
				fields = []string{"uuid", "targetPlayerId", "fellowType"}
			case "appointGuard":
				fields = []string{"uuid", "targetPlayerId"}
			case "setFellowReward":
				fields = []string{"uuid", "slotIds"}
			case "getGuard", "acceptGuard", "refuseGuard", "cancelInviteGuard":
				fields = []string{"uuid"}
			case "appointCaptain":
				fields = []string{"targetPlayerId"}
			case "apply":
				fields = []string{"slotId", "uuid", "donateCount"}
			case "donate":
				fields = []string{"uuid", "itemId", "count"}
			case "getUnionReward":
				fields = []string{"uuid", "slotId"}
			case "getDonation", "refreshUnionShip", "stashUnionReward", "restoreUnionReward":
				fields = []string{"uuid"}
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid union sea request")}, nil
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if k == "slotIds" {
					values, err := integers(v)
					if err != nil || len(values) > 4 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid fellow reward slots")}, nil
					}
					args[k] = values
				} else if k == "uuid" {
					u, ok := v.(string)
					if !ok || len(u) == 0 || len(u) > 100 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid union voyage")}, nil
					}
					args[k] = u
				} else {
					n, ok := message.Integer(v)
					if !ok || n < 0 || n > 9007199254740991 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid union sea number")}, nil
					}
					args[k] = n
				}
			}
			inits := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, unionAccount: unionInitial, seaUnionAccount: seaUnionInitial}
			targetAccount := ""
			if op == "appointCaptain" || op == "inviteGuard" || op == "appointGuard" {
				found, er := m.Context.Store.RolesByID([]int64{args.N("targetPlayerId")})
				if er != nil {
					return message.Result{}, er
				}
				target := found[args.N("targetPlayerId")]
				if target == nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "captain unavailable")}, nil
				}
				targetAccount = target.Account
				if _, exists := inits[targetAccount]; !exists {
					inits[targetAccount] = func() *storage.Role {
						return &storage.Role{ID: 0, Account: targetAccount, Attributes: map[string]any{}}
					}
				}
			}
			var out any
			var notices []gameplay.SeaUnionGuardNotice
			roles, err := m.Context.Store.TransactionMany(inits, func(roles map[string]*storage.Role) error {
				r := roles[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("union sea actor changed")
				}
				if err := m.Context.Engine.Sync(r); err != nil {
					return err
				}
				var target *storage.Role
				if targetAccount != "" {
					target = roles[targetAccount]
					if target.ID != args.N("targetPlayerId") {
						return gameplay.Deny("captain identity changed")
					}
				}
				var er error
				before, er := gameplay.SeaUnionSnapshot(roles[seaUnionAccount])
				if er != nil {
					return er
				}
				out, er = m.Context.Engine.SeaUnion(roles[seaUnionAccount], roles[unionAccount], r, target, op, args)
				if er != nil {
					return er
				}
				if er = m.Context.Engine.Sync(r); er != nil {
					return er
				}
				notices, er = m.Context.Engine.SeaUnionChanges(before, roles[seaUnionAccount], roles[unionAccount])
				return er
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
			for _, notice := range notices {
				m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.OpCode, Data: notice.Data})
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
