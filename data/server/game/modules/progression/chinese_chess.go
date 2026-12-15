package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChineseChess(reg *message.Registry) {
	for _, op := range []string{"syncUserData", "enter", "enterPractice", "move", "movePractice", "operate", "operatePractice"} {
		reg.Register("chineseChess", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chess request")}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad()
			}
			keys := map[string]bool{"activityId": true}
			args := gameconfig.Row{}
			if op == "move" || op == "movePractice" {
				keys["x"] = true
				keys["y"] = true
				keys["isPowerOn"] = true
			}
			if op == "operate" || op == "operatePractice" {
				keys["type"] = true
				t, ok := message.Integer(obj["type"])
				if !ok || t < 0 || t > 2 {
					return bad()
				}
				if t == 2 {
					keys["skinId"] = true
				} else {
					keys["gameNo"] = true
				}
			}
			if len(obj) != len(keys) {
				return bad()
			}
			for k, v := range obj {
				if !keys[k] {
					return bad()
				}
				if k == "isPowerOn" {
					b, ok := v.(bool)
					if !ok {
						return bad()
					}
					args[k] = b
				} else {
					n, ok := message.Integer(v)
					if !ok || n < 0 || n > 9007199254740991 {
						return bad()
					}
					args[k] = n
				}
			}
			if args.N("activityId") != 840 || !s.Authenticated || s.RoleID <= 0 {
				return bad()
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad()
			}
			var push any
			var rankRoles []*storage.Role
			if op == "syncUserData" || op == "operate" {
				rankRoles, err = m.Context.Store.DisplayRankingProjection(m.Context.Engine.ActivityRankingProjection(840))
				if err != nil {
					return message.Result{}, err
				}
			}
			result, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID || r.Account != s.Account {
					return nil, gameplay.Deny("chess identity changed")
				}
				data, er := m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "chineseChess."+op, args, func(c *storage.Role) (any, error) {
					out, er := m.Context.Engine.ChineseChess(c, op, args)
					if er != nil {
						return nil, er
					}
					if rankRoles != nil {
						if er = m.Context.Engine.ChineseChessRankView(c, rankRoles, out); er != nil {
							return nil, er
						}
					}
					return out, nil
				})
				if er != nil {
					return nil, er
				}
				push, er = m.Context.Engine.ChineseChessData(r)
				return data, er
			})
			if err == nil && result.Response.Code == nil {
				result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 500, Data: push})
			}
			return result, err
		})
	}
}
