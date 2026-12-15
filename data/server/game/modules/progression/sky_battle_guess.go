package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleGuess(reg *message.Registry, world string) {
	for _, op := range []string{"getGuess", "setGuess", "guessReward"} {
		op := op
		reg.Register("skyBattle", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId", "round"}
			if op == "setGuess" {
				keys = append(keys, "guessTeamIds")
			}
			obj, err := egyptRequest(q, keys...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky roster request")}, nil
			}
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok || activity != 805 {
				return bad()
			}
			round, ok := message.Integer(obj["round"])
			if !ok || round != 1 {
				return bad()
			}
			var picks []int64
			if op == "setGuess" {
				raw, ok := obj["guessTeamIds"].([]any)
				if !ok || len(raw) != 3 {
					return bad()
				}
				for _, x := range raw {
					n, ok := message.Integer(x)
					if !ok || n <= 0 {
						return bad()
					}
					picks = append(picks, n)
				}
			}
			var out any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("sky roster role mismatch")
				}
				var er error
				out, er = m.Context.Engine.SkyBattleGuess(rs[world], rs[s.Account], op, activity, round, picks)
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
