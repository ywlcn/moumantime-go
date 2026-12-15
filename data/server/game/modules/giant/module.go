package giant

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

type Module struct{ Context *message.Context }

func (*Module) Name() string { return "giant" }
func (m *Module) RegisterHandlers(reg *message.Registry) {
	reg.Register("giant", "setFightSpeed", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid speed")
			}
			id, ok := message.Integer(v["tid"])
			row := m.Context.Engine.Config.Get("FightSpeed", id)
			if !ok || row == nil {
				return nil, gameplay.Deny("unknown speed")
			}
			// Client IsFinishesByCount(unlock_cons, 1): age gate OR first-recharge.
			cons := row.A("unlock_cons")
			if len(cons) > 0 {
				okSpeed := false
				var last error
				for _, con := range cons {
					if err = m.Context.Engine.Require(r, con, 0); err == nil {
						okSpeed = true
						break
					}
					last = err
				}
				if !okSpeed {
					if last != nil {
						return nil, last
					}
					return nil, gameplay.Deny("condition not satisfied")
				}
			}
			r.Set(1104, id)
			return map[string]any{}, nil
		})
	})
	for _, op := range []string{"giveWine", "resetWine", "nodeActive", "combinationSkillLvUp", "oneKeyStarUp"} {
		op := op
		reg.Register("giant", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid giant progression request")
				}
				if op == "oneKeyStarUp" {
					list, ok := v["tidList"].([]any)
					if !ok || len(list) == 0 || len(list) > 200 {
						return nil, gameplay.Deny("invalid giant list")
					}
					ids := []int64{}
					for _, raw := range list {
						id, ok := message.Integer(raw)
						if !ok {
							return nil, gameplay.Deny("duplicate giant")
						}
						ids = append(ids, id)
					}
					return map[string]any{}, m.Context.Engine.GiantStarUpAll(r, ids)
				}
				id, ok := message.Integer(v["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid giant ID")
				}
				switch op {
				case "giveWine":
					item, ok := message.Integer(v["item"])
					if !ok {
						return nil, gameplay.Deny("invalid wine")
					}
					return m.Context.Engine.GiantWine(r, id, item, false)
				case "resetWine":
					return m.Context.Engine.GiantWine(r, id, 0, true)
				case "nodeActive":
					err = m.Context.Engine.GiantNode(r, id)
				case "combinationSkillLvUp":
					err = m.Context.Engine.GiantCombination(r, id)
				}
				return map[string]any{}, err
			})
		})
	}
	for _, op := range []string{"equipUnlock", "equipLv", "equipLink", "skinLevelUp", "dress", "changeDefaultSkin", "godhoodUp", "godhoodFight", "godhoodPromote", "godhoodEngravingUp"} {
		op := op
		reg.Register("giant", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid giant development request")
				}
				id, ok := message.Integer(v["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid giant development ID")
				}
				var value int64
				if op == "equipLink" || op == "godhoodUp" {
					key := "linkTid"
					if op == "godhoodUp" {
						key = "count"
					}
					value, ok = message.Integer(v[key])
					if !ok {
						return nil, gameplay.Deny("invalid development argument")
					}
				}
				switch op {
				case "equipUnlock", "equipLv", "equipLink":
					err = m.Context.Engine.GiantEquipment(r, op, id, value)
				case "skinLevelUp", "dress", "changeDefaultSkin":
					err = m.Context.Engine.GiantSkin(r, op, id)
				default:
					return m.Context.Engine.Godhood(r, op, id, value)
				}
				return map[string]any{}, err
			})
		})
	}
	reg.Register("giant", "visit", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid visit request")
			}
			chapter, a := message.Integer(v["chapter"])
			count, b := message.Integer(v["count"])
			free, c := false, true
			if raw := v["isFree"]; raw != nil {
				free, c = raw.(bool)
			}
			if !a || !b || !c {
				return nil, gameplay.Deny("invalid visit arguments")
			}
			return m.Context.Engine.GiantVisit(r, chapter, count, free)
		})
	})
	for _, op := range []string{"unlock", "levelUp", "breakThrough", "gainShareAward", "starUp"} {
		op := op
		reg.Register("giant", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid giant request")
				}
				key := "tid"
				if op == "gainShareAward" {
					key = "giantTid"
				}
				id, ok := message.Integer(v[key])
				if !ok {
					return nil, gameplay.Deny("invalid giant ID")
				}
				e := m.Context.Engine
				switch op {
				case "starUp":
					useAny := false
					if raw, exists := v["useAnyGiantPiece"]; exists {
						var valid bool
						useAny, valid = raw.(bool)
						if !valid {
							return nil, gameplay.Deny("invalid universal fragment option")
						}
					}
					err = e.GiantStarUp(r, id, useAny)
				case "unlock":
					err = e.GiantUnlock(r, id)
				case "levelUp":
					n, ok := message.Integer(v["addLv"])
					if !ok {
						return nil, gameplay.Deny("invalid level count")
					}
					err = e.GiantLevel(r, id, n)
				case "breakThrough":
					err = e.GiantBreak(r, id)
				case "gainShareAward":
					return e.GiantShare(r, id)
				}
				return map[string]any{}, err
			})
		})
	}
}
