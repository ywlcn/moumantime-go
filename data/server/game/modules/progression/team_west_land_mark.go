package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

// Mark only existing, authoritative monster points. No exploration state is
// created by this route, and requests cannot supply the activity rules.
func (m *Module) registerTeamWestLandMark(reg *message.Registry) {
	reg.Register("teamWestLand", "markMonster", func(s *message.Session, q proto.Request) (message.Result, error) {
		refuse := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 3 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
			return refuse("invalid teamWestLand mark request")
		}
		args := gameconfig.Row{}
		for _, key := range []string{"activityId", "chapterId", "pointId"} {
			v, ok := message.Integer(obj[key])
			if !ok || v <= 0 || v > 9007199254740991 {
				return refuse("invalid teamWestLand mark identifier")
			}
			args[key] = v
		}
		if args.N("activityId") != gameplay.TeamWestLandActivityID {
			return refuse("wrong teamWestLand activity")
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || server <= 0 {
			return refuse("teamWestLand role mismatch")
		}
		world := fmt.Sprintf("\x00system/team-west-land/867/%d", server)
		nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return refuse("stale teamWestLand mark request")
		}
		var data any
		rows, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
			return &storage.Role{ID: 9000000000867, Account: world, Attributes: map[string]any{}}
		}}, func(rs map[string]*storage.Role) error {
			role := rs[s.Account]
			if role.ID != s.RoleID || gameplay.Get(role, 1061) != server {
				return gameplay.Deny("teamWestLand role changed")
			}
			rules, er := gameplay.TeamWestLandBoundMarkRules(rs[world])
			if er != nil {
				return er
			}
			data, er = m.Context.Engine.LimitedReceipt(role, nonce, q.Sequence, "teamWestLand.markMonster", obj, func(r *storage.Role) (any, error) {
				return m.Context.Engine.TeamWestLandMarkMonster(rs[world], r, rules, args)
			})
			return er
		})
		if gameplay.IsRefusal(err) {
			return refuse(err.Error())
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
