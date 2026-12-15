package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerCastSword(reg *message.Registry) {
	for _, op := range []string{"enter", "start", "move", "useItem", "gameEnd", "settle", "selectMate"} {
		reg.Register("castSword", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(v string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, v)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return refuse("invalid sword request")
			}
			fields := map[string]bool{"activityId": true}
			switch op {
			case "move":
				fields["direction"] = true
			case "useItem":
				fields["propId"] = true
				fields["num"] = true
				fields["param"] = true
			case "selectMate":
				fields["mateId"] = true
			}
			if len(obj) != len(fields) {
				return refuse("invalid sword fields")
			}
			args := gameconfig.Row{}
			for key, v := range obj {
				if !fields[key] {
					return refuse("unknown sword field")
				}
				if key == "param" {
					str, ok := v.(string)
					if !ok || len(str) > 20 {
						return refuse("invalid sword coordinates")
					}
					args[key] = str
				} else {
					n, ok := message.Integer(v)
					if !ok {
						return refuse("invalid sword number")
					}
					args[key] = n
				}
			}
			if args.N("activityId") != gameplay.CastSwordActivityID || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return refuse("sword actor or activity unavailable")
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return refuse("expired sword sequence")
			}
			var roles []*storage.Role
			if op == "enter" || op == "start" || op == "settle" {
				roles, err = m.Context.Store.DisplayRankingProjection(m.Context.Engine.ActivityRankingProjection(839))
				if err != nil {
					return message.Result{}, err
				}
			}
			if op == "move" {
				return m.castSwordPacketMove(s, q, args, nonce)
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID || r.Account != s.Account {
					return nil, gameplay.Deny("sword identity changed")
				}
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "castSword."+op, args, func(clone *storage.Role) (any, error) { return m.Context.Engine.CastSword(clone, op, args, roles) })
			})
		})
	}
}
