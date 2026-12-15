package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBuildRemaining(reg *message.Registry) {
	for _, op := range []string{"buildOneKey", "buildOneKeyMultiple", "getHomelessReward", "setElectrical", "setElectricalPriority", "triggerHomeless"} {
		reg.Register("build", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				if q.Data != nil {
					var err error
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid building request")
					}
				}
				switch op {
				case "triggerHomeless", "getHomelessReward":
					if len(obj) != 0 {
						return nil, gameplay.Deny("unexpected homeless task arguments")
					}
					if op == "triggerHomeless" {
						return map[string]any{}, m.Context.Engine.TriggerBuildHomeless(r)
					}
					return map[string]any{}, m.Context.Engine.ClaimBuildHomeless(r)
				case "setElectrical", "setElectricalPriority":
					id, ok := message.Integer(obj["tid"])
					if len(obj) != 1 || !ok {
						return nil, gameplay.Deny("invalid electricity request")
					}
					return map[string]any{}, m.Context.Engine.SetBuildElectrical(r, id, op == "setElectricalPriority")
				default:
					id, ok := message.Integer(obj["buildId"])
					usePopulation, valid := obj["usePopulation"].(bool)
					if !ok || !valid || len(obj) != 3 {
						return nil, gameplay.Deny("invalid one-key building request")
					}
					mode, multiple := int64(0), int64(1)
					if op == "buildOneKey" {
						mode, ok = message.Integer(obj["type"])
					} else {
						multiple, ok = message.Integer(obj["multiple"])
					}
					if !ok {
						return nil, gameplay.Deny("invalid one-key building mode")
					}
					cost, err := m.Context.Engine.BuildOneKey(r, id, multiple, mode, usePopulation)
					return map[string]any{"cost": cost}, err
				}
			})
		})
	}
	reg.Register("build", "visit", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 1 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid building visit")}, nil
		}
		id, ok := message.Integer(obj["playerId"])
		if !ok || id <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid building owner")}, nil
		}
		roles, err := m.Context.Store.RolesByID([]int64{id})
		if err != nil {
			return message.Result{}, err
		}
		r := roles[id]
		if r == nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "building owner unavailable")}, nil
		}
		data, err := m.Context.Engine.PublicBuildMirror(r)
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
