package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const lionTreasureWorld = "\x00system/lion-treasure-844"

func (m *Module) registerLionTreasure(reg *message.Registry, scope ...string) {
	world := lionTreasureWorld
	if len(scope) > 0 {
		world = scope[0]
	}
	for _, op := range []string{"firstEnter", "setBatchDraw", "selectRareAward", "draw", "view"} {
		reg.Register("lionTreasure", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("lion actor required")
			}
			fields := []string{"activityId"}
			if op == "setBatchDraw" {
				fields = append(fields, "flag")
			}
			if op == "selectRareAward" {
				fields = append(fields, "rareIndex")
			}
			if op == "draw" {
				fields = append(fields, "times")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad("invalid lion request")
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != 844 {
				return bad("unknown lion activity")
			}
			n, flag := int64(0), false
			if op == "setBatchDraw" {
				flag, ok = obj["flag"].(bool)
				if !ok {
					return bad("invalid batch flag")
				}
			}
			if op == "selectRareAward" || op == "draw" {
				key := "rareIndex"
				if op == "draw" {
					key = "times"
				}
				n, ok = message.Integer(obj[key])
				if !ok {
					return bad("invalid lion integer")
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired lion request")
			}
			inits := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000844, Attributes: map[string]any{}}
			}}
			var out any
			newDraw := false
			roles, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("lion owner mismatch")
				}
				if er := m.Context.Engine.Sync(r); er != nil {
					return er
				}
				var er error
				if op == "view" {
					out, er = m.Context.Engine.LionTreasure(rs[world], r, op, n, flag)
				} else {
					out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "lionTreasure."+op, obj, func(c *storage.Role) (any, error) {
						result, x := m.Context.Engine.LionTreasure(rs[world], c, op, n, flag)
						if x == nil && op == "draw" {
							for _, id := range result.(map[string]any)["ids"].([]int64) {
								if id == 9 {
									newDraw = true
								}
							}
						}
						return result, x
					})
				}
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			if newDraw {
				accounts, notice, er := gameplay.LionTreasureLastNotice(roles[world])
				if er != nil {
					return message.Result{}, er
				}
				if notice != nil {
					for _, a := range accounts {
						m.Context.Enqueue(a, proto.Push{Sequence: -3, OpCode: 1026, Data: notice})
					}
				}
			}
			m.Context.MarkChanged(s.Account)
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
