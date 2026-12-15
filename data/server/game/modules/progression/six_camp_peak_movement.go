package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) sixCampPeakQueueMarches(shared *storage.Role, actorID int64, world string) error {
	notices, err := m.Context.Engine.SixCampPeakMarchNotifications(shared, actorID, world)
	if err != nil {
		return err
	}
	for _, n := range notices {
		m.Context.Enqueue(n.Account, proto.Push{Sequence: -3, OpCode: 10230002, SixCampActivityID: 815, Data: n.Data})
	}
	return nil
}
func (m *Module) sixCampPeakMovementRequest(world string, s *message.Session, q proto.Request, op string, args gameconfig.Row) (message.Result, error) {
	return m.sixCampPeakBattleRequest(world, s, q, op, args)
}
