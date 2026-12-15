package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleTeam(reg *message.Registry, world string) {
	for _, op := range []string{"enter", "getTeamList", "getTeamDetail", "searchTeam", "createTeam", "applyJoin", "agreeJoin", "quitTeam", "kickout", "transferCaptain", "changeController"} {
		reg.Register("skyBattle", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			switch op {
			case "getTeamList":
				fields = append(fields, "zoneId")
			case "getTeamDetail", "searchTeam", "applyJoin":
				fields = append(fields, "teamId")
			case "createTeam":
				fields = append(fields, "teamName")
			case "agreeJoin":
				fields = append(fields, "applyPlayerId", "agree")
			case "kickout", "transferCaptain", "changeController":
				fields = append(fields, "targetPlayerId")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky battle team request")}, nil
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				switch key {
				case "teamName":
					v, ok := obj[key].(string)
					if !ok {
						return bad()
					}
					args[key] = v
				case "agree":
					v, ok := obj[key].(bool)
					if !ok {
						return bad()
					}
					args[key] = v
				default:
					v, ok := message.Integer(obj[key])
					if !ok || v < 0 || v > 9007199254740991 {
						return bad()
					}
					args[key] = v
				}
			}
			var out any
			var change *gameplay.SkyBattleTeamChange
			_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("sky battle role mismatch")
				}
				var er error
				out, change, er = m.Context.Engine.SkyBattleTeamCommand(rs[world], rs[s.Account], op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			if change != nil {
				for id, account := range change.Accounts {
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2760124, Data: &gameplay.SkyBattleTeamPush{Engine: m.Context.Engine, World: world, Recipient: id, Change: *change}})
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		})
	}
}
