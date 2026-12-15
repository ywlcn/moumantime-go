package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerEvergrande(reg *message.Registry) {
	m.registerEvergrandeWorld(reg, "", unionAccount)
}
func (m *Module) registerEvergrandeWorld(reg *message.Registry, testWorld, union string) {
	m.registerLocalEvergrandeAuction(reg, testWorld, union)
	for _, op := range []string{"getUnionHomeInfo", "getTributeRecord", "tribute", "revTribute", "revTributeLvAward", "hostingInfos", "modifyHosting", "getUnionBidInfo", "useAddBidCountItem"} {
		reg.Register("evergrande", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("activity identity unavailable")
			}
			input := q.Data
			if input == nil && (op == "getUnionHomeInfo" || op == "getTributeRecord" || op == "revTributeLvAward" || op == "getUnionBidInfo") {
				input = map[string]any{}
			}
			obj, err := message.Object(input)
			if err != nil {
				return bad("invalid evergrande fields")
			}
			fields := []string{}
			switch op {
			case "useAddBidCountItem":
				fields = []string{"count"}
			case "tribute":
				fields = []string{"activityId", "tributeItem", "count"}
			case "revTribute":
				fields = []string{"activityId", "tributeUid"}
			case "hostingInfos":
				fields = []string{"activityId", "unionId"}
			case "modifyHosting":
				fields = []string{"activityId", "unionId", "memberId", "type", "oldState"}
			}
			if len(obj) != len(fields) {
				return bad("invalid evergrande fields")
			}
			args := gameconfig.Row{}
			for _, k := range fields {
				n, ok := message.Integer(obj[k])
				if !ok || n < 0 || n > 9007199254740991 || n == 0 && k != "tributeUid" && k != "oldState" {
					return bad("invalid evergrande number")
				}
				args[k] = n
			}
			if len(fields) > 0 && op != "useAddBidCountItem" && args.N("activityId") != 865 {
				return bad("evergrande activity mismatch")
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
			w, err := m.Context.Store.LoadOrCreate(world, wi)
			if err != nil {
				return message.Result{}, err
			}
			rules, err := gameplay.EvergrandeBoundRules(w)
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			u, err := m.Context.Store.LoadOrCreate(union, ui)
			if err != nil {
				return message.Result{}, err
			}
			makers := map[string]func() *storage.Role{world: wi, union: ui, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			hosting := op == "hostingInfos" || op == "modifyHosting"
			if hosting || op == "getUnionBidInfo" {
				accounts, er := m.Context.Engine.EvergrandeParticipants(u, actor, rules)
				if er != nil {
					if gameplay.IsRefusal(er) {
						return bad(er.Error())
					}
					return message.Result{}, er
				}
				for _, account := range accounts {
					makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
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
				if r.ID != s.RoleID || r.Account != s.Account {
					return gameplay.Deny("activity identity changed")
				}
				bound, er := gameplay.EvergrandeBoundRules(rs[world])
				if er != nil {
					return er
				}
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "evergrande."+op, args, func(c *storage.Role) (any, error) {
					if op == "useAddBidCountItem" {
						return m.Context.Engine.EvergrandeUseBidCountItem(rs[world], rs[union], c, args.N("count"))
					}
					if op == "getUnionBidInfo" {
						queryRules, err := gameplay.EvergrandeBoundBidQueryRules(rs[world])
						if err != nil {
							return nil, err
						}
						if queryRules.Begin != bound.Begin || queryRules.End != bound.End {
							return nil, gameplay.Deny("evergrande bid schedule mismatch")
						}
						return m.Context.Engine.EvergrandeUnionBidInfo(rs[world], rs[union], c, rs)
					}
					if hosting {
						participants := make(map[string]*storage.Role, len(rs))
						for account, role := range rs {
							participants[account] = role
						}
						participants[c.Account] = c
						return m.Context.Engine.EvergrandeHosting(rs[world], rs[union], c, participants, bound, op, args)
					}
					return m.Context.Engine.EvergrandeTribute(rs[world], rs[union], c, gameplay.EvergrandeTributeRules{Begin: bound.Begin, End: bound.End}, op, args)
				})
				if er != nil {
					return er
				}
				for account, r := range rs {
					if account != world && account != union {
						if er = m.Context.Engine.Sync(r); er != nil {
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
