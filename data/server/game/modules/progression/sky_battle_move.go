package progression

import (
	"math"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func skyBattleCoordinate(v any) (float64, bool) {
	switch n := v.(type) {
	case float32:
		f := float64(n)
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	default:
		i, ok := message.Integer(v)
		return float64(i), ok
	}
}
func (m *Module) registerSkyBattleMove(reg *message.Registry, world string) {
	reg.Register("skyBattle", "move", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky battle position")}, nil
		}
		obj, err := egyptRequest(q, "activityId", "position")
		if err != nil {
			return bad()
		}
		act, ok := message.Integer(obj["activityId"])
		if !ok {
			return bad()
		}
		position, err := message.Object(obj["position"])
		if err != nil || len(position) != 4 {
			return bad()
		}
		x, ok := skyBattleCoordinate(position["x"])
		if !ok {
			return bad()
		}
		y, ok := skyBattleCoordinate(position["y"])
		if !ok {
			return bad()
		}
		stamp, ok := message.Integer(position["time"])
		if !ok || stamp > 9007199254740991 {
			return bad()
		}
		birth, ok := position["birth"].(bool)
		if !ok {
			return bad()
		}
		var out any
		var accounts map[int64]string
		var room, team, period int64
		_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("sky battle role mismatch")
			}
			var er error
			out, accounts, room, team, er = m.Context.Engine.SkyBattleMove(rs[world], rs[s.Account], act, x, y, stamp, birth)
			if er == nil {
				period, er = gameplay.SkyBattleMotionPeriod(rs[world])
			}
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		for id, account := range accounts {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2760120, Data: &gameplay.SkyBattlePositionNotice{Engine: m.Context.Engine, World: world, Room: room, Team: team, Period: period, Recipient: id}})
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	})
}
