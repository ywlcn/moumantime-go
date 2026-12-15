package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleSettle(reg *message.Registry, world string) {
	reg.Register("skyBattle", "getRoomSettle", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId", "roomId", "timeId")
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky settlement request")}, nil
		}
		if err != nil {
			return bad()
		}
		args := gameconfig.Row{}
		for _, key := range []string{"activityId", "roomId", "timeId"} {
			v, ok := message.Integer(obj[key])
			if !ok || v < 0 {
				return bad()
			}
			args[key] = v
		}
		var out any
		rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("sky settlement role mismatch")
			}
			var er error
			out, er = m.Context.Engine.SkyBattleRoomSettle(rs[world], rs[s.Account], args)
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		changed, err := rs[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	})
}
