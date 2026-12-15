package battle

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

type Module struct{ Context *message.Context }

func (*Module) Name() string { return "battle" }
func list(v any) ([]int64, error) {
	a, ok := v.([]any)
	if !ok {
		return nil, gameplay.Deny("invalid list")
	}
	out := make([]int64, len(a))
	for i, x := range a {
		n, ok := message.Integer(x)
		if !ok {
			return nil, gameplay.Deny("invalid integer")
		}
		out[i] = n
	}
	return out, nil
}
func (m *Module) RegisterHandlers(reg *message.Registry) {
	for _, op := range []string{"fightNormal", "fightBoss", "gainChapterReward", "startOneKey", "clearOneKeyData"} {
		op := op
		reg.Register("mission", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				switch op {
				case "fightBoss":
					return e.MissionBoss(r)
				case "gainChapterReward":
					return e.MissionReward(r)
				case "fightNormal":
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid fight request")
					}
					id, ok := message.Integer(v["fightTid"])
					heal, valid := v["isHeal"].(bool)
					if !ok || !valid {
						return nil, gameplay.Deny("invalid fight arguments")
					}
					return e.MissionNormal(r, id, heal)
				case "startOneKey":
					if gameplay.Get(r, gameplay.Key(2004, 10)) == 0 {
						return nil, gameplay.Deny("mission locked")
					}
					r.Set(5030, gameplay.Get(r, 1030))
					for _, id := range []int64{6030, 7030, 8030} {
						r.Set(id, 0)
					}
				case "clearOneKeyData":
					for _, id := range []int64{5030, 6030, 7030, 8030} {
						r.Set(id, 0)
					}
				}
				return map[string]any{}, nil
			})
		})
	}
	reg.Register("giant", "setTeamGiant", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid team request")
			}
			slots, err := list(v["teamTidList"])
			if err != nil {
				return nil, err
			}
			giants, err := list(v["giantTidList"])
			if err != nil {
				return nil, err
			}
			if raw, exists := v["etype"]; exists {
				kind, ok := message.Integer(raw)
				if !ok {
					return nil, gameplay.Deny("invalid team type")
				}
				if kind != 0 {
					return map[string]any{}, m.Context.Engine.SetSeaTeam(r, kind, slots, giants)
				}
			}
			return map[string]any{}, m.Context.Engine.SetCombatTeam(r, slots, giants)
		})
	})
	for _, op := range []string{"summonSoldier", "healSoldier", "soliderLevelUp"} {
		op := op
		reg.Register("build", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid army request")
				}
				if op == "soliderLevelUp" {
					id, ok := message.Integer(v["soldierTid"])
					if !ok {
						return nil, gameplay.Deny("invalid soldier ID")
					}
					return map[string]any{}, m.Context.Engine.UpgradeSoldier(r, id)
				}
				if op == "summonSoldier" {
					id, a := message.Integer(v["buildTid"])
					n, b := message.Integer(v["count"])
					if !a || !b {
						return nil, gameplay.Deny("invalid recruitment arguments")
					}
					return map[string]any{}, m.Context.Engine.SummonSoldier(r, id, n)
				}
				ids, err := list(v["soldierTypes"])
				if err != nil {
					return nil, err
				}
				counts, err := list(v["counts"])
				if err != nil {
					return nil, err
				}
				return map[string]any{}, m.Context.Engine.HealSoldiers(r, ids, counts)
			})
		})
	}
}
