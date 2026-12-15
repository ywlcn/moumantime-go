package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampFloorAward(reg *message.Registry, world string) {
	for _, op := range []string{"gainFloorAward"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if sixCampVariantRequestID(q) != 0 {
				return m.sixCampCatalogRequest(world, s, q, "gainFloorAward")
			}
			fields := []string{"activityId"}
			if op != "getFloorUnionNum" {
				fields = append(fields, "floorId")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp report fields")}, nil
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != 812 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp activity")}, nil
			}
			args := gameconfig.Row{"activityId": id}
			if op != "getFloorUnionNum" {
				uid, valid := message.Integer(obj["floorId"])
				if !valid || uid <= 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp union")}, nil
				}
				args["floorId"] = uid
			}
			var data any
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampGainFloorAward(rs[world], rs[s.Account], args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			response := proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}
			return message.Result{Response: response}, nil
		})
	}
}
