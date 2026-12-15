package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const rankSummaryAccount = "\x00system/rank-summaries"

func (m *Module) registerRankSummary(reg *message.Registry) {
	reg.Register("rankSummary", "getSummary", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			v, err := message.Object(q.Data)
			if err != nil || len(v) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected rank summary arguments")}, nil
			}
		}
		actors, err := m.Context.Store.RolesByAccount([]string{s.Account})
		if err != nil {
			return message.Result{}, err
		}
		actor := actors[s.Account]
		if actor == nil || actor.ID != s.RoleID {
			return message.Result{Response: proto.Refuse(q.Sequence, "rank summary role ownership mismatch")}, nil
		}
		ids, minPeriod, maxPeriod := m.Context.Engine.RankSummaryScope()
		roles, err := m.Context.Store.RankSummaryParticipants(gameplay.Get(actor, 1061), ids, minPeriod, maxPeriod)
		if err != nil {
			return message.Result{}, err
		}
		var data *gameplay.RankSummaryResult
		_, err = m.Context.Store.Transaction(rankSummaryAccount, func() *storage.Role {
			return &storage.Role{ID: 9000000000014, Account: rankSummaryAccount, Attributes: map[string]any{}}
		}, func(archive *storage.Role) error {
			var err error
			data, err = m.Context.Engine.RankSummary(actor, archive, roles)
			return err
		})
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
