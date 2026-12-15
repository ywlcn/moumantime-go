package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTower(reg *message.Registry) {
	reg.Register("rift", "startBattle", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid rift request")
			}
			id, ok := message.Integer(v["levelId"])
			_, valid := v["crush"].(bool)
			if !ok || !valid {
				return nil, gameplay.Deny("invalid rift arguments")
			}
			return m.Context.Engine.RiftFight(r, id)
		})
	})
	for _, op := range []string{"fight", "scan", "selectPack", "setAutoEnable", "setAutoPreference"} {
		op := op
		reg.Register("tower", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if op == "scan" {
					return e.TowerScan(r)
				}
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid tower request")
				}
				switch op {
				case "fight":
					if _, ok := v["crush"].(bool); !ok {
						return nil, gameplay.Deny("invalid crush flag")
					}
					// A client crush flag never bypasses server combat.
					return e.TowerFight(r)
				case "selectPack":
					id := int64(0)
					if raw, exists := v["tid"]; exists && raw != nil {
						var ok bool
						id, ok = message.Integer(raw)
						if !ok {
							return nil, gameplay.Deny("invalid talent ID")
						}
					}
					return map[string]any{}, e.TowerSelect(r, id)
				case "setAutoEnable":
					enable, ok := v["isAuto"].(bool)
					if !ok || gameplay.Get(r, gameplay.Key(2004, 983)) == 0 {
						return nil, gameplay.Deny("automatic tower selection locked")
					}
					r.Set(8073, enable)
				case "setAutoPreference":
					ids, err := integers(v["tidList"])
					if err != nil {
						return nil, err
					}
					if gameplay.Get(r, gameplay.Key(2004, 983)) == 0 || len(ids) > len(e.Config.Tables["TowerPack"]) {
						return nil, gameplay.Deny("invalid tower preference")
					}
					seen := map[int64]bool{}
					for _, id := range ids {
						if seen[id] || e.Config.Get("TowerPack", id) == nil {
							return nil, gameplay.Deny("invalid tower preference")
						}
						seen[id] = true
					}
					for i := 0; i < len(e.Config.Tables["TowerPack"]); i++ {
						id := int64(0)
						if i < len(ids) {
							id = ids[i]
						}
						r.Set(gameplay.Key(9073, int64(i)), id)
					}
				}
				return map[string]any{}, nil
			})
		})
	}
}
