package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

// Other native doAction operations require their own verified event logic.
func (m *Module) registerFiveHillAskHelp(reg *message.Registry) {
	reg.Register("fiveHill", "doAction", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 2 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
			return bad("invalid five hill action")
		}
		id, ok := message.Integer(obj["activityId"])
		actions, er := integers(obj["actionList"])
		if ok && id == gameplay.FiveHillActivityID && er == nil && len(actions) == 1 && (actions[0] == 1 || actions[0] == 3) {
			return m.fiveHillLocalRequest(s, q, "localAction")
		}
		if !ok || id != gameplay.FiveHillActivityID || er != nil || len(actions) != 1 || actions[0] != 2 {
			return bad("unsupported five hill action")
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || server <= 0 {
			return bad("five hill identity mismatch")
		}
		world := fmt.Sprintf("\x00system/five-hill/%d/%d", id, server)
		nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return bad("stale five hill action")
		}
		var data any
		var notices map[string]*gameplay.FiveHillHelpPush
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
			return &storage.Role{ID: 9000000000863, Account: world, Attributes: map[string]any{}}
		}}, func(rows map[string]*storage.Role) error {
			r := rows[s.Account]
			if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
				return gameplay.Deny("five hill identity changed")
			}
			var er error
			data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "fiveHill.doAction", obj, func(c *storage.Role) (any, error) {
				var e error
				notices, e = m.Context.Engine.FiveHillAskHelp(rows[world], c, id)
				if e != nil {
					return nil, e
				}
				return map[string]any{}, nil
			})
			return er
		})
		if gameplay.IsRefusal(err) {
			return bad(err.Error())
		}
		if err != nil {
			return message.Result{}, err
		}
		for account, n := range notices {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 50370104, Data: n})
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
