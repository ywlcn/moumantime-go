package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJigsawPuzzle(reg *message.Registry) {
	reg.Register("jigsawPuzzle", "activate", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		id, ok := message.Integer(obj["activityId"])
		index, valid := message.Integer(obj["indexId"])
		if err != nil || len(obj) != 2 || !ok || !valid {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid puzzle request")}, nil
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.JigsawPuzzleActivate(r, id, index) })
	})
}
