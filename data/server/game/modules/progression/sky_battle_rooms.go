package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleRooms(reg *message.Registry, world string) {
	for _, op := range []string{"getZoneList", "getRoomList", "getRoomDetail"} {
		reg.Register("skyBattle", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op != "getZoneList" {
				fields = append(fields, "zoneId", "timeId")
			}
			if op == "getRoomDetail" {
				fields = append(fields, "roomId")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky battle room request")}, nil
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				v, ok := message.Integer(obj[key])
				if !ok || v < 0 || v > 9007199254740991 {
					return bad()
				}
				args[key] = v
			}
			var out any
			_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("sky battle role mismatch")
				}
				var er error
				out, er = m.Context.Engine.SkyBattleRoomQuery(rs[world], rs[s.Account], op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		})
	}
}
