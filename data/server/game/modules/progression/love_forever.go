package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"unicode/utf8"
)

func (m *Module) registerLoveForever(reg *message.Registry) { m.registerLoveForeverWorld(reg, "") }
func (m *Module) registerLoveForeverWorld(reg *message.Registry, testWorld string) {
	for _, op := range []string{"syncData", "enter", "like", "getFriendList", "getFriendById", "sendGift", "lookGiftBag", "getGiftBag", "getSettleShowReward", "getShowList", "getShowDetail", "joinShow", "getMeetingReward", "getMeetingRewardBatch", "getBarrage"} {
		reg.Register("loveForever", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad("invalid love-forever fields")
			}
			fields := map[string]bool{"activityId": true}
			switch op {
			case "getFriendList":
				fields["isUnion"] = true
			case "getFriendById":
				fields["targetId"] = true
			case "sendGift":
				for _, k := range []string{"targetPlayerId", "giftId", "giftNum", "blessing", "doubleCheck"} {
					fields[k] = true
				}
			case "getShowDetail":
				fields["showId"] = true
			case "joinShow":
				fields["showId"] = true
				fields["attendAll"] = true
			case "getMeetingReward":
				fields["showId"] = true
				fields["idx"] = true
			}
			if len(obj) != len(fields) {
				return bad("invalid love-forever fields")
			}
			a := gameconfig.Row{}
			for k, v := range obj {
				if !fields[k] {
					return bad("unknown love-forever field")
				}
				switch k {
				case "isUnion", "attendAll", "doubleCheck":
					b, ok := v.(bool)
					if !ok {
						return bad("invalid boolean")
					}
					a[k] = b
				case "blessing":
					if v == nil {
						a[k] = ""
						continue
					}
					str, ok := v.(string)
					if !ok || !utf8.ValidString(str) || utf8.RuneCountInString(str) > 80 {
						return bad("invalid blessing")
					}
					a[k] = str
				default:
					n, ok := message.Integer(v)
					if !ok || n < 0 || n > 9007199254740991 || (k != "idx" && n == 0) {
						return bad("invalid love-forever number")
					}
					a[k] = n
				}
			}
			if a.N("activityId") != 855 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("activity identity unavailable")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = gameplay.LoveForeverWorldAccount(gameplay.Get(actor, 1061))
			}
			initial := func() *storage.Role { return gameplay.LoveForeverWorldInitial(world) }
			w, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			peer := ""
			if op == "sendGift" {
				peer, err = m.Context.Engine.LoveForeverPeer(w, a.N("targetPlayerId"))
				if err != nil {
					return message.Result{}, err
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired activity sequence")
			}
			makers := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			if peer != "" && peer != s.Account {
				makers[peer] = func() *storage.Role { return m.Context.Initialize(peer) }
			}
			var data any
			applied := false
			var notices []gameplay.LoveForeverNotice
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID || r.Account != s.Account {
					return gameplay.Deny("activity identity changed")
				}
				before, er := m.Context.Engine.LoveForeverEventState(rs[world])
				if er != nil {
					return er
				}
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "loveForever."+op, a, func(c *storage.Role) (any, error) {
					applied = true
					return m.Context.Engine.LoveForever(rs[world], c, rs[peer], op, a)
				})
				if er != nil {
					return er
				}
				for account, v := range rs {
					if account != world {
						if er = m.Context.Engine.Sync(v); er != nil {
							return er
						}
					}
				}
				notices, er = m.Context.Engine.LoveForeverNotices(rs[world], before)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			pushes := []proto.Push{}
			for account, r := range rs {
				if account == world {
					continue
				}
				m.Context.MarkChanged(account)
				snap, er := m.Context.Engine.LoveForeverSnapshot(rs[world], r.ID)
				if er != nil {
					return message.Result{}, er
				}
				if applied && op == "sendGift" && account == peer {
					snap.(map[string]any)["barrage"] = map[string]any{"senderId": s.RoleID, "receiverId": r.ID, "giftId": a.N("giftId"), "giftNum": data.(map[string]any)["costNum"]}
				}
				push := proto.Push{Sequence: -3, OpCode: 51730003, Data: snap}
				if account == s.Account {
					pushes = append(pushes, push)
				} else {
					m.Context.Enqueue(account, push)
				}
			}
			for _, n := range notices {
				p := proto.Push{Sequence: -3, OpCode: n.Opcode, Data: n.Data}
				if n.Account == s.Account {
					pushes = append(pushes, p)
				} else {
					m.Context.Enqueue(n.Account, p)
				}
			}
			// Consumers also retrieve the complete meeting list; the push is a prompt
			// to refresh only, never an uncommitted speculative meeting broadcast.
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
