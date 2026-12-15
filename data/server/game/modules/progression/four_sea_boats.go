package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFourSeaBoats(reg *message.Registry) { m.registerFourSeaBoatsWorld(reg, "") }
func (m *Module) registerFourSeaBoatsWorld(reg *message.Registry, testWorld string) {
	for _, op := range []string{"unlockBoat", "selectBoat"} {
		reg.Register("fourSea", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("fourSea identity unavailable")
			}
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 {
				return bad("invalid fourSea boat fields")
			}
			args := gameconfig.Row{}
			for _, key := range []string{"activityId", "boatId"} {
				n, ok := message.Integer(obj[key])
				if !ok || n <= 0 || n > 9007199254740991 {
					return bad("invalid fourSea boat number")
				}
				args[key] = n
			}
			if args.N("activityId") != 866 {
				return bad("fourSea activity mismatch")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = fmt.Sprintf("\x00system/fourSea/%d", gameplay.Get(actor, 1061))
			}
			wi := func() *storage.Role {
				return &storage.Role{ID: 9000000000866, Account: world, Attributes: map[string]any{}}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired activity sequence")
			}
			var data any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: wi, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID || actor.Account != s.Account {
					return gameplay.Deny("fourSea identity changed")
				}
				rules, er := gameplay.FourSeaBoundBoatRules(rs[world])
				if er != nil {
					return er
				}
				data, er = m.Context.Engine.LimitedReceipt(actor, nonce, q.Sequence, "fourSea."+op, args, func(r *storage.Role) (any, error) { return m.Context.Engine.FourSeaBoats(r, rules, op, args) })
				if er != nil {
					return er
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
