package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSonOfGods(reg *message.Registry) {
	for _, op := range []string{"enter", "toggle"} {
		reg.Register("sonofgods", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			rank := int64(0)
			if op == "enter" {
				if !sonOfGodsEmpty(q.Data) {
					return message.Result{Response: proto.Refuse(q.Sequence, "unexpected god entry fields")}, nil
				}
			} else {
				obj, err := message.Object(q.Data)
				n, ok := message.Integer(obj["rank"])
				if err != nil || len(obj) != 1 || !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid god selection")}, nil
				}
				rank = n
			}
			roles, err := m.Context.Store.DisplayRankingProjection(m.Context.Engine.ActivityRankingProjection(gameplay.SonOfGodsActivityID))
			if err != nil {
				return message.Result{}, err
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired god request")}, nil
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "sonofgods."+op, q.Data, func(actor *storage.Role) (any, error) { return m.Context.Engine.SonOfGods(actor, roles, op, rank) })
			})
		})
	}
}

func sonOfGodsEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(x) == 0
	case []any:
		return len(x) == 0
	}
	return false
}
