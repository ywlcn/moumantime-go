package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
)

func (m *Module) sixCampPeakTileRequest(world string, s *message.Session, q proto.Request, op string, args gameconfig.Row) (message.Result, error) {
	return m.sixCampPeakBattleRequest(world, s, q, op, args)
}
