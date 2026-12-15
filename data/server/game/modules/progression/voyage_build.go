package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerVoyageBuild(reg *message.Registry) {
	for _, op := range []string{"enter", "usrHammer"} {
		reg.Register("voyage", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			id, valid := message.Integer(obj["activityId"])
			if err != nil || len(obj) != 1 || !valid || id != gameplay.VoyageBuildActivityID {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid voyage request")}, nil
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired voyage request")}, nil
			}
			// Other players contribute only to the displayed totalScore. Hammer
			// consumption and prizes depend exclusively on the live actor state.
			roles, err := m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"1061", "503302004"}, Data: []string{"voyage-build:v1"}})
			if err != nil {
				return message.Result{}, err
			}
			result, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "voyage."+op, obj, func(actor *storage.Role) (any, error) { return m.Context.Engine.VoyageBuild(actor, op, roles) })
			})
			if err == nil && result.Response.Code == nil {
				if data, ok := result.Response.Data.(map[string]any); ok {
					result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 12102, Data: map[string]any{"totalScore": data["totalScore"]}}, proto.Push{Sequence: -3, OpCode: 12103, Data: map[string]any{"totalScore": data["personalScore"]}})
				}
			}
			return result, err
		})
	}
}
