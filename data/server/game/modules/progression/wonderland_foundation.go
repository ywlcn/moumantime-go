package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandFoundation(reg *message.Registry, world string) {
	m.registerWonderlandHelpReceive(reg, world)
	m.registerWonderlandDonate(reg, world)
	m.registerWonderlandWorship(reg, world)
	m.registerWonderlandGuardian(reg, world)
	m.registerWonderlandOpenBox(reg, world)
	m.registerWonderlandLight(reg, world)
	m.registerWonderlandChoose(reg, world)
	m.registerWonderlandRoster(reg, world)
	for _, op := range []string{"getIslandList", "enterActivity", "getUserData", "leaveActivity", "move", "explore", "enterFloor", "floorBoxList", "floorBoxReceive", "helpLogList"} {
		reg.Register("wonderland", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "floorBoxReceive" {
				keys = append(keys, "floorId")
			}
			if op == "move" {
				keys = []string{"activityId", "isLandId", "position"}
			}
			if op == "explore" {
				keys = []string{"activityId", "position", "eventId", "autoFlag"}
			}
			if op == "leaveActivity" {
				keys = nil
			}
			obj, err := egyptRequest(q, keys...)
			activity := int64(0)
			if err == nil && op != "leaveActivity" {
				var ok bool
				activity, ok = message.Integer(obj["activityId"])
				if !ok || activity != gameplay.WonderlandActivityID {
					err = gameplay.Deny("invalid wonderland activity")
				}
			}
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland request")}, nil
			}
			var island, x, y int64
			var floorID int64
			if op == "floorBoxReceive" {
				var ok bool
				floorID, ok = message.Integer(obj["floorId"])
				if !ok || floorID < 1 || floorID > 99 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland floor")}, nil
				}
			}
			if op == "move" || op == "explore" {
				var ok bool
				island, ok = message.Integer(obj["isLandId"])
				if op == "explore" {
					ok = obj["eventId"] == nil && (obj["autoFlag"] == nil || obj["autoFlag"] == false || obj["autoFlag"] == true)
				}
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid island")}, nil
				}
				pos, posErr := message.Object(obj["position"])
				if posErr != nil || len(pos) != 2 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid position")}, nil
				}
				x, ok = message.Integer(pos["x"])
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid x")}, nil
				}
				y, ok = message.Integer(pos["y"])
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid y")}, nil
				}
			}
			var out any
			var realtime map[string][]*gameplay.WonderlandRealtimePush
			var recipients map[string]int64
			var latticePush any
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("wonderland role mismatch")
				}
				if obj["autoFlag"] == true {
					if er := m.Context.Engine.WonderlandHelperAllowed(rs[s.Account]); er != nil {
						return er
					}
				}
				var er error
				if op == "getIslandList" {
					out, er = m.Context.Engine.WonderlandIslandList(rs[world], rs[s.Account], activity)
				} else if op == "helpLogList" {
					out, er = m.Context.Engine.WonderlandHelpLog(rs[world], rs[s.Account], activity)
				} else if op == "floorBoxList" || op == "floorBoxReceive" {
					out, er = m.Context.Engine.WonderlandFloorBox(rs[world], rs[s.Account], op, activity, floorID)
				} else if op == "enterFloor" {
					out, er = m.Context.Engine.WonderlandEnterFloor(rs[world], rs[s.Account], activity)
				} else if op == "explore" {
					out, recipients, latticePush, er = m.Context.Engine.WonderlandExplore(rs[world], rs[s.Account], activity, gameplay.WonderlandPosition{X: x, Y: y})
				} else if op == "move" {
					out, er = m.Context.Engine.WonderlandMove(rs[world], rs[s.Account], activity, island, gameplay.WonderlandPosition{X: x, Y: y})
				} else {
					out, er = m.Context.Engine.WonderlandFoundation(rs[world], rs[s.Account], op, activity)
				}
				if er == nil && (op == "move" || op == "enterActivity" || op == "getUserData" || op == "leaveActivity" || op == "enterFloor" || op == "floorBoxReceive") {
					realtime, er = m.Context.Engine.WonderlandRealtime(rs[world], rs[s.Account], op)
				}
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.enqueueWonderlandRealtime(realtime)
			if op == "explore" {
				m.Context.MarkChanged(s.Account)
				for account := range recipients {
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 28869, Data: latticePush})
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
