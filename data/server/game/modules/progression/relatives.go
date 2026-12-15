package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const relativesWorldAccount = "\x00system/relatives-codes:v1"

func relativesWorld() *storage.Role {
	return &storage.Role{Account: relativesWorldAccount, ID: 9000000000218, Attributes: map[string]any{}}
}
func (m *Module) registerRelatives(reg *message.Registry) {
	for _, op := range []string{"generate", "parseCode", "bind", "onlyBind", "apply", "appoint", "getReward", "kizuna"} {
		reg.Register("relatives", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			args := map[string]any{}
			if q.Data != nil {
				var err error
				args, err = message.Object(q.Data)
				if err != nil {
					return refuse("invalid relative request")
				}
			}
			var id, build int64
			code := ""
			switch op {
			case "generate", "apply", "getReward":
				if len(args) != 0 {
					return refuse("unexpected relative arguments")
				}
			case "appoint":
				var ok bool
				id, ok = message.Integer(args["relativeId"])
				if !ok || id <= 0 || id >= 20000 {
					return refuse("invalid relative id")
				}
				build, ok = message.Integer(args["buildTid"])
				if !ok || build < 0 || len(args) != 2 {
					return refuse("invalid relative building")
				}
			case "kizuna":
				var ok bool
				id, ok = message.Integer(args["tid"])
				if !ok || id <= 0 || len(args) != 1 {
					return refuse("invalid relative kizuna")
				}
			default:
				var ok bool
				code, ok = args["code"].(string)
				if !ok || (len(code) != 20 && len(code) != 24) {
					return refuse("invalid relative code")
				}
				for _, v := range code {
					if !(v >= '0' && v <= '9' || v >= 'a' && v <= 'f') {
						return refuse("invalid relative code")
					}
				}
				if op == "parseCode" {
					if len(args) != 1 {
						return refuse("unexpected relative arguments")
					}
				} else {
					if len(args) != 3 {
						return refuse("incomplete relative binding")
					}
					for _, key := range []string{"wechatName", "wechatAvatar"} {
						v, ok := args[key].(string)
						if !ok || len(v) > 2048 {
							return refuse("invalid relative profile")
						}
					}
				}
			}
			initial := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			var peer gameplay.RelativeIdentity
			usesWorld := op == "generate" || op == "parseCode" || op == "bind" || op == "onlyBind"
			if usesWorld {
				initial[relativesWorldAccount] = relativesWorld
				if op != "generate" {
					world, err := m.Context.Store.LoadOrCreate(relativesWorldAccount, relativesWorld)
					if err != nil {
						return message.Result{}, err
					}
					codes, err := gameplay.ReadRelativesCodes(world)
					if err != nil {
						return message.Result{}, err
					}
					var ok bool
					peer, ok = codes.Codes[code]
					if !ok || peer.Account == "" || peer.ID <= 0 || peer.Account == s.Account || peer.ID == s.RoleID || peer.Account == relativesWorldAccount {
						return refuse("relative code unavailable")
					}
					initial[peer.Account] = func() *storage.Role { return &storage.Role{Account: peer.Account, Attributes: map[string]any{}} }
				}
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID || actor.Account != s.Account {
					return gameplay.Deny("relative actor changed")
				}
				if gameplay.Get(actor, gameplay.Key(2004, 5777)) == 0 {
					return gameplay.Deny("relatives locked")
				}
				if peer.Account != "" {
					p := rs[peer.Account]
					if p.ID != peer.ID || p.Account != peer.Account || gameplay.Get(p, 1061) != peer.Server || gameplay.Get(actor, 1061) != peer.Server {
						return gameplay.Deny("relative peer changed")
					}
					codes, er := gameplay.ReadRelativesCodes(rs[relativesWorldAccount])
					if er != nil {
						return er
					}
					if codes.Codes[code] != peer {
						return gameplay.Deny("relative code changed")
					}
					ps, er := gameplay.ReadRelatives(p)
					if er != nil {
						return er
					}
					if ps.Code != code {
						return gameplay.Deny("relative code invalid")
					}
				}
				var er error
				switch op {
				case "generate":
					var c string
					c, er = m.Context.Engine.RelativesGenerate(rs[relativesWorldAccount], actor)
					data = map[string]any{"code": c}
				case "parseCode":
					data = map[string]any{"playerId": peer.ID}
				case "bind", "onlyBind":
					er = m.Context.Engine.RelativesBind(rs[relativesWorldAccount], actor, rs[peer.Account], code)
					data = map[string]any{}
				default:
					data, er = m.Context.Engine.RelativesCommand(actor, op, id, build)
				}
				if er != nil {
					return er
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return refuse(err.Error())
				}
				return message.Result{}, err
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			out := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
			if op != "parseCode" && op != "generate" {
				snapshot, er := gameplay.RelativesSnapshot(roles[s.Account])
				if er != nil {
					return message.Result{}, er
				}
				out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 218000, Data: snapshot})
				m.Context.MarkChanged(s.Account)
				if peer.Account != "" {
					m.Context.MarkChanged(peer.Account)
					m.Context.Enqueue(peer.Account, proto.Push{Sequence: -3, OpCode: 218000, Data: &gameplay.RelativesRefresh{}})
				}
			}
			return out, nil
		})
	}
}
