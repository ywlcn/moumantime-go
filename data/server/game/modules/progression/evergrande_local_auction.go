package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLocalEvergrandeAuction(reg *message.Registry, testWorld, union string) {
	for _, op := range []string{"getCurBidRoundInfo", "getLandBidInfo", "playerBid", "getPlayerBidHistory", "getUnionBidHistory", "getUnionBidResult", "hostingRecord", "enter", "welcome", "select", "next", "gowork", "activateBuff"} {
		reg.Register("evergrande", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("activity identity unavailable")
			}
			input := q.Data
			if input == nil {
				input = map[string]any{}
			}
			obj, err := message.Object(input)
			if err != nil {
				return bad("invalid evergrande fields")
			}
			fields := []string{}
			switch op {
			case "hostingRecord":
				fields = []string{"activityId", "unionId"}
			case "select":
				fields = []string{"index"}
			case "gowork":
				fields = []string{"type", "id"}
			case "getLandBidInfo":
				fields = []string{"landUid"}
			case "playerBid":
				fields = []string{"activityId", "landUid"}
			case "getUnionBidResult":
				fields = []string{"unionId"}
			}
			if len(obj) != len(fields) {
				return bad("invalid evergrande fields")
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				v, ok := message.Integer(obj[key])
				if !ok || v < 0 || v == 0 && key != "index" || v > 9007199254740991 {
					return bad("invalid evergrande number")
				}
				args[key] = v
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = fmt.Sprintf("\x00system/evergrande/%d", gameplay.Get(actor, 1061))
			}
			wi := func() *storage.Role {
				return &storage.Role{ID: 9000000000865, Account: world, Attributes: map[string]any{}}
			}
			ui := func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: union, Attributes: map[string]any{}}
			}
			unions, err := m.Context.Store.LoadOrCreate(union, ui)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.LocalEvergrandeAccounts(unions)
			if err != nil {
				return message.Result{}, err
			}
			makers := map[string]func() *storage.Role{world: wi, union: ui, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, account := range accounts {
				makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired activity sequence")
			}
			var data any
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("activity identity changed")
				}
				current, er := gameplay.LocalEvergrandeAccounts(rs[union])
				if er != nil {
					return er
				}
				for _, account := range current {
					if rs[account] == nil {
						return gameplay.ErrUnionParticipants
					}
				}
				run := func(c *storage.Role) (any, error) {
					participants := make(map[string]*storage.Role, len(rs))
					for key, value := range rs {
						participants[key] = value
					}
					participants[c.Account] = c
					switch op {
					case "enter", "welcome", "select", "next", "gowork", "activateBuff":
						return m.Context.Engine.LocalEvergrandeBusiness(rs[world], rs[union], c, participants, op, args)
					}
					return m.Context.Engine.LocalEvergrandeAuction(rs[world], rs[union], c, participants, op, args)
				}
				if op == "playerBid" || op == "welcome" || op == "select" || op == "next" || op == "gowork" || op == "activateBuff" {
					data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "evergrande."+op, args, run)
				} else {
					data, er = run(r)
				}
				if er != nil {
					return er
				}
				for account, role := range rs {
					if account != world && account != union {
						if er = m.Context.Engine.Sync(role); er != nil {
							return er
						}
					}
				}
				return nil
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			for account := range rs {
				if account != world && account != union {
					m.Context.MarkChanged(account)
				}
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
