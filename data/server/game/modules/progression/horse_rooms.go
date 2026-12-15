package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

// This account is outside the public username alphabet. The shared record is
// stored in the existing roles table/file backend; it never receives assets.
const horseRoomAccount = "\x00system/horse-rooms"

func horseRoomInitial() *storage.Role {
	return &storage.Role{ID: 9000000000001, Account: horseRoomAccount, Attributes: map[string]any{}}
}
func (m *Module) horseSoloAvailable(s *message.Session) error {
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return err
	}
	shared, err := m.Context.Store.LoadOrCreate(horseRoomAccount, horseRoomInitial)
	if err != nil {
		return err
	}
	busy, err := m.Context.Engine.HorseRoomBusy(shared, actor.ID)
	if err != nil {
		return err
	}
	if busy {
		return gameplay.Deny("leave horse room before solo matchmaking")
	}
	return nil
}

func (m *Module) horseRoomRequest(s *message.Session, q proto.Request, op string, args map[string]int64) (message.Result, error) {
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	var out *gameplay.HorseRoomResult
	_, err = m.Context.Store.Transaction(horseRoomAccount, func() *storage.Role {
		return &storage.Role{ID: 9000000000001, Account: horseRoomAccount, Attributes: map[string]any{}}
	}, func(shared *storage.Role) error {
		var err error
		out, err = m.Context.Engine.HorseRoomCommand(shared, actor, op, args)
		return err
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	// Durable room commits precede notifications. Receipt projection may be
	// retried by enter after a write failure, without losing or duplicating credit.
	for _, delivery := range out.Deliveries {
		m.Context.Enqueue(delivery.Account, proto.Push{Sequence: -3, OpCode: int(delivery.Push.Code), Data: delivery.Push.Data})
	}
	return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
		m.Context.Engine.ApplyHorseRoomReceipt(r, out)
		return out.Data, nil
	})
}

func (m *Module) registerHorseRooms(reg *message.Registry) {
	for _, op := range []string{"createRoom", "joinRoom", "prepare", "startRoom", "leaveRoom", "kickPlayer"} {
		op := op
		reg.Register("horseRace", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			m.horseMu.Lock()
			defer m.horseMu.Unlock()
			args := map[string]int64{}
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid room request")}, nil
				}
				for key, value := range obj {
					switch key {
					case "wechatAvatar", "wechatName":
						if text, ok := value.(string); !ok || len(text) > 1024 {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid room profile")}, nil
						}
					case "isPrepare", "newPlayer":
						v, ok := value.(bool)
						if !ok {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid room flag")}, nil
						}
						if v {
							args[key] = 1
						}
					default:
						v, ok := message.Integer(value)
						if !ok {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid room argument")}, nil
						}
						args[key] = v
					}
				}
			}
			return m.horseRoomRequest(s, q, op, args)
		})
	}
}
