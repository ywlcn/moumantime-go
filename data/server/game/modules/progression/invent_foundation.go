package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) inventMutation(s *message.Session, q proto.Request, change func(*storage.Role) (any, error)) (message.Result, error) {
	var snapshot gameplay.InventSnapshot
	out, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
		if er := m.Context.Engine.InventPrepare(r); er != nil {
			return nil, er
		}
		data, er := change(r)
		if er != nil {
			return nil, er
		}
		snapshot, er = m.Context.Engine.InventSnapshot(r)
		return data, er
	})
	if err == nil && out.Response.Code == nil {
		out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 612054, Data: snapshot})
	}
	return out, err
}

func (m *Module) registerInventFoundation(reg *message.Registry) {
	for _, op := range []string{"setPassword", "verifyPassword", "changePassword", "startForceReset", "cancelForceReset", "setLock", "expandWarehouse"} {
		reg.Register("invent", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.inventMutation(s, q, func(r *storage.Role) (any, error) {
				obj := map[string]any{}
				var err error
				if q.Data != nil {
					obj, err = message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid invention request")
					}
				}
				switch op {
				case "setLock":
					if len(obj) != 2 {
						return nil, gameplay.Deny("invalid invention lock arguments")
					}
					id, a := message.Integer(obj["id"])
					locked, b := obj["locked"].(bool)
					if !a || !b {
						return nil, gameplay.Deny("invalid invention lock")
					}
					err = m.Context.Engine.InventSetLock(r, id, locked)
				case "expandWarehouse":
					if len(obj) != 0 {
						return nil, gameplay.Deny("unexpected warehouse arguments")
					}
					err = m.Context.Engine.InventExpand(r)
				default:
					password, newPassword := "", ""
					remember := false
					want := 0
					if op == "setPassword" || op == "verifyPassword" {
						want = 1
						var ok bool
						password, ok = obj["password"].(string)
						if !ok {
							return nil, gameplay.Deny("invalid secondary password format")
						}
					}
					if op == "verifyPassword" {
						want = 2
						var ok bool
						remember, ok = obj["rememberLogin"].(bool)
						if !ok {
							return nil, gameplay.Deny("invalid secondary password preference")
						}
					}
					if op == "changePassword" {
						want = 2
						var a, b bool
						password, a = obj["oldPassword"].(string)
						newPassword, b = obj["newPassword"].(string)
						if !a || !b {
							return nil, gameplay.Deny("invalid secondary password format")
						}
					}
					if len(obj) != want {
						return nil, gameplay.Deny("invalid secondary password arguments")
					}
					err = m.Context.Engine.InventPassword(r, op, password, newPassword, remember)
				}
				return map[string]any{}, err
			})
		})
	}
}
