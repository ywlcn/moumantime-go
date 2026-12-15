package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func treasureObject(v any) (map[string]any, error) {
	m, err := message.Object(v)
	if err != nil {
		return nil, gameplay.Deny("invalid treasure request")
	}
	return m, nil
}
func treasureInteger(m map[string]any, key string) (int64, error) {
	n, ok := message.Integer(m[key])
	if !ok || n < 0 || n > 9007199254740991 {
		return 0, gameplay.Deny("invalid treasure integer")
	}
	return n, nil
}
func treasureIDs(v any) ([]int64, error) {
	out := []int64{}
	switch a := v.(type) {
	case []any:
		for _, v := range a {
			n, ok := message.Integer(v)
			if !ok || n <= 0 {
				return nil, gameplay.Deny("invalid treasure instance list")
			}
			out = append(out, n)
		}
	case []int64:
		out = append(out, a...)
	default:
		return nil, gameplay.Deny("invalid treasure instance list")
	}
	if len(out) > 200 {
		return nil, gameplay.Deny("treasure batch too large")
	}
	return out, nil
}
func treasureBool(v any) (bool, error) {
	if b, ok := v.(bool); ok {
		return b, nil
	}
	n, ok := message.Integer(v)
	if ok && (n == 0 || n == 1) {
		return n == 1, nil
	}
	return false, gameplay.Deny("invalid treasure flag")
}

func (m *Module) registerTreasureEquipment(reg *message.Registry) {
	for _, op := range []string{"discompose", "forge", "grub", "inherit", "refine", "refineConfirm", "smelt", "starUp", "takeOff", "upgradeCombine", "wear"} {
		reg.Register("treasure", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if op == "wear" {
					raw, ok := q.Data.([]any)
					if !ok {
						return nil, gameplay.Deny("invalid treasure equipment list")
					}
					wear := []gameplay.TreasureWear{}
					for _, v := range raw {
						obj, err := treasureObject(v)
						if err != nil {
							return nil, err
						}
						id, err := treasureInteger(obj, "id")
						if err != nil {
							return nil, err
						}
						g, err := treasureInteger(obj, "giantId")
						if err != nil {
							return nil, err
						}
						wear = append(wear, gameplay.TreasureWear{ID: id, GiantID: g})
					}
					return m.Context.Engine.TreasureWearEquipment(r, wear)
				}
				obj, err := treasureObject(q.Data)
				if err != nil {
					return nil, err
				}
				integer := func(key string) (int64, error) { return treasureInteger(obj, key) }
				switch op {
				case "forge", "grub":
					id := int64(0)
					if op == "forge" {
						id, err = integer("id")
						if err != nil {
							return nil, err
						}
					}
					count, err := integer("count")
					if err != nil {
						return nil, err
					}
					auto, err := treasureBool(obj["isAutoDiscompose"])
					if err != nil {
						return nil, err
					}
					ad := false
					if op == "grub" {
						ad, err = treasureBool(obj["isAd"])
						if err != nil {
							return nil, err
						}
					}
					return m.Context.Engine.TreasureDrawEquipment(r, op, id, count, ad, auto)
				case "discompose", "smelt":
					ids, err := treasureIDs(obj["ids"])
					if err != nil {
						return nil, err
					}
					return m.Context.Engine.TreasureDiscompose(r, ids, op == "smelt")
				case "inherit":
					cur, err := integer("curId")
					if err != nil {
						return nil, err
					}
					selected, err := integer("selectId")
					if err != nil {
						return nil, err
					}
					return m.Context.Engine.TreasureInherit(r, cur, selected)
				case "upgradeCombine":
					tid, err := integer("tid")
					if err != nil {
						return nil, err
					}
					return map[string]any{}, m.Context.Engine.TreasureUpgradeCombine(r, tid)
				default:
					id, err := integer("id")
					if err != nil {
						return nil, err
					}
					switch op {
					case "takeOff":
						return m.Context.Engine.TreasureTakeOff(r, id)
					case "refine", "refineConfirm":
						slot, err := integer("slotId")
						if err != nil {
							return nil, err
						}
						return m.Context.Engine.TreasureRefine(r, id, slot, op == "refineConfirm")
					case "starUp":
						ids, err := treasureIDs(obj["useIdKeyList"])
						if err != nil {
							return nil, err
						}
						stones, err := integer("useStoneCount")
						if err != nil {
							return nil, err
						}
						return m.Context.Engine.TreasureStarUp(r, id, ids, stones)
					}
				}
				return nil, gameplay.Deny("unknown treasure operation")
			})
		})
	}
}
