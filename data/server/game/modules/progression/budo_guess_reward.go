package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBudoGuessReward(reg *message.Registry) {
	reg.Register("budo", "guessReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 3 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
			return bad("invalid budo guess request")
		}
		id, iok := message.Integer(obj["activityId"])
		stage, sok := message.Integer(obj["stage"])
		round, rok := message.Integer(obj["round"])
		if !iok || !sok || !rok || id != gameplay.BudoActivityID || stage < 1 || stage > 2 || round < 1 || round > 9007199254740991 {
			return bad("invalid budo round")
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || server <= 0 {
			return bad("budo role mismatch")
		}
		world := fmt.Sprintf("\x00system/budo/864/%d", server)
		nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return bad("stale budo guess request")
		}
		var data any
		rows, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
			return &storage.Role{ID: 9000000000864, Account: world, Attributes: map[string]any{}}
		}}, func(rs map[string]*storage.Role) error {
			r := rs[s.Account]
			if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
				return gameplay.Deny("budo role changed")
			}
			var er error
			data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "budo.guessReward", obj, func(c *storage.Role) (any, error) {
				return m.Context.Engine.BudoGuessReward(rs[world], c, id, stage, round)
			})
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
