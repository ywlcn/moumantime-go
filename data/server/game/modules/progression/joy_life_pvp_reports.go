package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifePVPReports(reg *message.Registry, world string) {
	for _, op := range []string{"getCampScoreRecord", "getPlayerPvpScore", "getPvpReport"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			field := "campId"
			if op == "getPlayerPvpScore" {
				field = "playerId"
			}
			if op == "getPvpReport" {
				field = "userId"
			}
			obj, err := egyptRequest(q, "activityId", field)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life report request")}, nil
			}
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, k := range []string{"activityId", field} {
				v, ok := message.Integer(obj[k])
				if !ok || v <= 0 || v > 9007199254740991 {
					return bad()
				}
				args[k] = v
			}
			var out any
			_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("report role mismatch")
				}
				var er error
				if args.N("activityId") == 817 {
					out, er = m.Context.Engine.JoyLifeSkyPVPReports(rs[world], rs[s.Account], op, args)
				} else if args.N("activityId") == 816 {
					out, er = m.Context.Engine.JoyLifeCivilPVPReports(rs[world], rs[s.Account], op, args)
				} else {
					out, er = m.Context.Engine.JoyLifePVPReports(rs[world], rs[s.Account], op, args)
				}
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		})
	}
}
