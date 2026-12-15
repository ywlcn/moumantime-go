package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSnake(reg *message.Registry) {
	for _, op := range []string{"enterPanel", "playStart", "playRestart", "playNextChapter", "playPause", "playResult", "playRevive", "getEvolutionReward", "sweep"} {
		reg.Register("snake", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(v string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, v)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return refuse("invalid snake request")
			}
			fields := map[string]bool{"activityId": true}
			if op != "enterPanel" {
				if op == "getEvolutionReward" {
					fields["tid"] = true
				} else {
					fields["chapter"] = true
				}
			}
			if op == "playPause" {
				fields["playInfo"] = true
				fields["token"] = true
			}
			if op == "playResult" {
				fields["processInfo"] = true
				fields["token"] = true
				fields["result"] = true
				fields["deadType"] = true
			}
			if len(obj) != len(fields) {
				return refuse("invalid snake fields")
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if !fields[k] {
					return refuse("unknown snake field")
				}
				if k == "deadType" && v == nil {
					args[k] = nil
					continue
				}
				if k == "processInfo" || k == "playInfo" {
					info, er := message.Object(v)
					if er != nil || len(info) != 6 {
						return refuse("invalid snake process")
					}
					converted := map[string]any{}
					for _, key := range []string{"direction", "curGroupValue", "reviveGot", "helmetGot", "reviveUse", "helmetUse"} {
						n, ok := message.Integer(info[key])
						if !ok {
							return refuse("invalid snake process number")
						}
						converted[key] = n
					}
					args[k] = converted
					continue
				}
				n, ok := message.Integer(v)
				if !ok {
					return refuse("invalid snake number")
				}
				args[k] = n
			}
			if args.N("activityId") != 837 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return refuse("snake identity or activity unavailable")
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return refuse("expired snake sequence")
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if r.ID != s.RoleID || r.Account != s.Account {
					return nil, gameplay.Deny("snake identity changed")
				}
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "snake."+op, args, func(c *storage.Role) (any, error) { return m.Context.Engine.Snake(c, op, args) })
			})
		})
	}
}
