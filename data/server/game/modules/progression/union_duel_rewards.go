package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerUnionDuelRewards(reg *message.Registry) {
	for _, op := range []string{"enter", "getGroupReward", "getLastRankingReward", "personTodayRank", "applyRankDetail", "groupRank"} {
		reg.Register("unionDuel", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			x, err := message.Object(q.Data)
			if err != nil || len(x) != 1 {
				return bad("invalid union duel request")
			}
			id, ok := message.Integer(x["activityId"])
			if !ok || id != gameplay.UnionDuelActivityID || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("invalid union duel identity")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			if actor.ID != s.RoleID || gameplay.Get(actor, 1061) <= 0 {
				return bad("union duel role mismatch")
			}
			world := fmt.Sprintf("\x00system/union-duel/%d/%d", id, gameplay.Get(actor, 1061))
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("stale union duel request")
			}
			var result any
			rows, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
				s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
				world: func() *storage.Role {
					return &storage.Role{ID: 9000000000862, Account: world, Attributes: map[string]any{}}
				},
			}, func(rows map[string]*storage.Role) error {
				r := rows[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("union duel role mismatch")
				}
				var er error
				result, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "unionDuel."+op, x, func(c *storage.Role) (any, error) { return m.Context.Engine.UnionDuelRewards(rows[world], c, op, id) })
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
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: result, Changed: changed}}, nil
		})
	}
}
