package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const ceremonyAccount = "\x00system/ceremonies"

func ceremonyInitial() *storage.Role {
	return &storage.Role{ID: 9000000000004, Account: ceremonyAccount, Attributes: map[string]any{}}
}

func (m *Module) registerCeremony(reg *message.Registry) {
	for _, op := range []string{"getEnemies", "gainAdAward", "start", "getRecord", "getRoomList", "settle", "getDefendRecord", "getRoomInfo", "join", "draw"} {
		reg.Register("ceremony", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := map[string]any{}
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid ceremony request")}, nil
				}
				for key, value := range obj {
					switch key {
					case "sameUnion", "free", "prev", "getMyCeremony":
						if _, ok := value.(bool); !ok {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid ceremony filter")}, nil
						}
						args[key] = value
					case "itemCount", "roomId", "index", "targetId", "lastId":
						if key == "lastId" && value == nil {
							args[key] = int64(0)
							continue
						}
						n, ok := message.Integer(value)
						if !ok || n < 0 || n > 9007199254740991 {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid ceremony integer")}, nil
						}
						args[key] = n
					default:
						return message.Result{Response: proto.Refuse(q.Sequence, "unknown ceremony argument")}, nil
					}
				}
			}
			var out any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{ceremonyAccount: ceremonyInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				r := roles[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				if err := m.Context.Engine.Sync(r); err != nil {
					return err
				}
				before := map[string]any{}
				for k, v := range r.Attributes {
					before[k] = v
				}
				var err error
				out, err = m.Context.Engine.CeremonyCommand(roles[ceremonyAccount], r, op, args)
				if err != nil {
					return err
				}
				if err = m.Context.Engine.Sync(r); err != nil {
					return err
				}
				return m.Context.Engine.ObserveActivities(r, before)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			r := roles[s.Account]
			dt, err := r.Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}
			if activity := m.Context.Engine.ActivityConditions(r); len(activity) > 0 {
				result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": activity}})
			}
			return result, nil
		})
	}
}
