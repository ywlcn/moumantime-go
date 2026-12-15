package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampPeakBootstrap(reg *message.Registry, world string) {
	for _, op := range []string{"getImperialRecord", "getPeakCampJoinList"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.sixCampPeakRequest(world, s, q, op)
		})
	}
}
func (m *Module) sixCampPeakRequest(world string, s *message.Session, q proto.Request, op string) (message.Result, error) {
	obj, err := egyptRequest(q, "activityId")
	if err != nil {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak fields")}, nil
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || id != gameplay.SixCampPeakActivityID {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak activity")}, nil
	}
	if op == "getImperialRecord" || op == "playerBaseData" {
		return m.sixCampPeakBattleRequest(world, s, q, op, gameconfig.Row{"activityId": id})
	}
	var data any
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("peak role ownership mismatch")
		}
		var er error
		data, er = m.Context.Engine.SixCampPeakBootstrap(rs[world], rs[s.Account], op, gameconfig.Row{"activityId": id})
		return er
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	var changed []any
	if op == "playerBaseData" {
		changed, err = m.Context.Engine.SixCampPeakIntroAttributes(roles[s.Account])
		if err != nil {
			return message.Result{}, err
		}
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
}
