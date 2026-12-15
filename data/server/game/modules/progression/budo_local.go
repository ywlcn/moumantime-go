package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBudoLocal(reg *message.Registry) {
	for _, op := range []string{"enter", "enterHero", "refreshMatch", "balance", "matchEnter", "finalEnter", "worship", "battle", "rank", "guessBase", "supportBase", "myGuess", "mySupport", "eliminatorRank"} {
		op := op
		reg.Register("budo", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("invalid budo request")
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				args[k] = v
				if n, ok := message.Integer(v); ok {
					args[k] = n
				}
			}
			if args.N("activityId") != gameplay.BudoActivityID {
				return bad("invalid budo activity")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			server := gameplay.Get(actor, 1061)
			if actor.ID != s.RoleID || server <= 0 {
				return bad("budo identity mismatch")
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("stale budo request")
			}
			world := fmt.Sprintf("\x00system/budo/864/%d", server)
			var data any
			rows, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role { return &storage.Role{ID: 9000000000864, Account: world} }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
					return gameplay.Deny("budo identity changed")
				}
				var er error
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "budo."+op, obj, func(c *storage.Role) (any, error) { return m.Context.Engine.BudoLocal(rs[world], c, op, args) })
				return er
			})
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rows[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
