package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMobeiItems(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"useItem", "report"} {
		reg.Register("mobei", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args, err := message.Object(q.Data)
			key := "type"
			if op == "report" {
				key = "slotTid"
			}
			value, ok := message.Integer(args[key])
			if err != nil || !ok || value <= 0 || len(args) != 1 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei item/report argument")}, nil
			}
			if op == "report" {
				if _, exists := s.ChatRooms["2-"]; !exists && len(s.ChatRooms) >= 8 {
					return message.Result{Response: proto.Refuse(q.Sequence, "too many chat subscriptions")}, nil
				}
			}
			data, v, dt, err := m.mobeiRun(s, world, unions, initial, op, value)
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
			if op == "useItem" {
				result.BeforeResponse = s.MobeiDiff(v)
			} else {
				receipt := data.(gameplay.MobeiReportReceipt)
				result.Response.Data = map[string]any{}
				if s.ChatRooms == nil {
					s.ChatRooms = map[string]message.ChatCursor{}
				}
				if _, ok := s.ChatRooms["2-"]; !ok {
					s.ChatRooms["2-"] = message.ChatCursor{Scope: receipt.Scope, After: receipt.Message.ID - 1}
				}
				// The message is already committed. A transient read failure must not invite
				// a second send; retain the cursor and let the existing heartbeat retry.
				result.Pushes, _ = m.pollChat(s)
			}
			return result, nil
		})
	}
}
