package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWithYou(reg *message.Registry) { m.registerWithYouWorld(reg, "") }
func (m *Module) registerWithYouWorld(reg *message.Registry, testWorld string) {
	for _, op := range []string{"firstEnter", "suggest", "search", "invite", "accept", "reject", "go", "claimSerendipity"} {
		reg.Register("withYou", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad("invalid with-you fields")
			}
			a := gameconfig.Row{}
			fields := map[string]bool{"activity": true}
			switch op {
			case "suggest":
				fields["size"] = true
				fields["singledog"] = true
			case "search":
				fields["playerId"] = true
			case "invite", "reject":
				fields["invitee"] = true
			case "accept":
				fields["inviter"] = true
			case "go":
				fields["ten"] = true
			case "claimSerendipity":
				fields["size"] = true
			}
			if len(obj) != len(fields) {
				return bad("invalid with-you fields")
			}
			for k, v := range obj {
				if !fields[k] {
					return bad("unknown with-you field")
				}
				if k == "ten" || k == "singledog" {
					b, ok := v.(bool)
					if !ok {
						return bad("invalid boolean")
					}
					a[k] = b
				} else if op == "reject" && k == "invitee" {
					vs, ok := v.([]any)
					if !ok || len(vs) == 0 || len(vs) > 20 {
						return bad("invalid rejection list")
					}
					ids := []int64{}
					seen := map[int64]bool{}
					for _, v := range vs {
						n, ok := message.Integer(v)
						if !ok || n <= 0 || seen[n] {
							return bad("invalid rejected player")
						}
						seen[n] = true
						ids = append(ids, n)
					}
					a[k] = ids
				} else {
					n, ok := message.Integer(v)
					if !ok || n <= 0 || n > 9007199254740991 {
						return bad("invalid with-you number")
					}
					a[k] = n
				}
			}
			if a.N("activity") != 838 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("with-you identity unavailable")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = gameplay.WithYouWorldAccount(gameplay.Get(actor, 1061))
			}
			initial := func() *storage.Role { return gameplay.WithYouWorldInitial(world) }
			w, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			peer, err := m.Context.Engine.WithYouPeer(w, s.RoleID, op, a)
			if err != nil {
				return message.Result{}, err
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired with-you sequence")
			}
			makers := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			if peer != "" && peer != s.Account {
				makers[peer] = func() *storage.Role { return m.Context.Initialize(peer) }
			}
			var data any
			var before, after map[string]any
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID || r.Account != s.Account {
					return gameplay.Deny("with-you identity changed")
				}
				var er error
				before, er = m.Context.Engine.WithYouViews(rs[world])
				if er != nil {
					return er
				}
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "withYou."+op, a, func(c *storage.Role) (any, error) { return m.Context.Engine.WithYou(rs[world], c, rs[peer], op, a) })
				if er != nil {
					return er
				}
				for account, r := range rs {
					if account != world {
						if er = m.Context.Engine.Sync(r); er != nil {
							return er
						}
					}
				}
				after, er = m.Context.Engine.WithYouViews(rs[world])
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			for account := range rs {
				if account != world {
					m.Context.MarkChanged(account)
				}
			}
			pushes := []proto.Push{}
			for account, v := range after {
				b, _ := json.Marshal(before[account])
				z, _ := json.Marshal(v)
				if account == s.Account {
					pushes = append(pushes, proto.Push{Sequence: -3, OpCode: 2050001, Data: v})
				} else if string(b) != string(z) {
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2050001, Data: v})
				}
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
