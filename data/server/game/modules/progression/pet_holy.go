package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPetHoly(reg *message.Registry) {
	for _, op := range []string{"unlockHoly", "starUpHoly", "resetHoly", "bind", "unbind"} {
		reg.Register("pet", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				want := 1
				if op == "bind" {
					want = 2
				}
				if err != nil || len(obj) != want {
					return nil, gameplay.Deny("invalid holy pet request")
				}
				field := "tid"
				if op == "bind" || op == "unbind" {
					field = "holyPetId"
				}
				id, ok := message.Integer(obj[field])
				if !ok || id <= 0 {
					return nil, gameplay.Deny("invalid holy pet id")
				}
				switch op {
				case "unlockHoly":
					err = m.Context.Engine.UnlockHolyPet(r, id)
				case "starUpHoly":
					err = m.Context.Engine.UpgradeHolyPet(r, id)
				case "resetHoly":
					return m.Context.Engine.ResetHolyPet(r, id)
				case "bind":
					target, valid := message.Integer(obj["targetPetId"])
					if !valid || target <= 0 {
						return nil, gameplay.Deny("invalid holy follower")
					}
					err = m.Context.Engine.BindHolyPet(r, id, target)
				case "unbind":
					err = m.Context.Engine.BindHolyPet(r, id, 0)
				}
				return map[string]any{}, err
			})
		})
	}
}
