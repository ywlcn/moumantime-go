package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerRunes(reg *message.Registry) {
	for _, op := range []string{"changeTotem", "compoundStone", "fuseStone", "inlayStone", "lockStone", "oneKeyCompound", "refreshStone", "replaceStoneProp", "unloadStone", "unlockBox", "unlockTiled"} {
		reg.Register("rune", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid rune request")
				}
				integer := func(name string) (int64, error) {
					id, ok := message.Integer(obj[name])
					if !ok {
						return 0, gameplay.Deny("invalid rune integer")
					}
					return id, nil
				}
				want := map[string]int{"changeTotem": 2, "compoundStone": 1, "fuseStone": 1, "inlayStone": 3, "lockStone": 2, "oneKeyCompound": 4, "refreshStone": 1, "replaceStoneProp": 1, "unloadStone": 1, "unlockBox": 1, "unlockTiled": 2}[op]
				if len(obj) != want {
					return nil, gameplay.Deny("unexpected rune fields")
				}
				switch op {
				case "compoundStone", "fuseStone":
					ids, err := integers(obj["stoneIdList"])
					if err != nil {
						return nil, err
					}
					return m.Context.Engine.CompoundRuneStone(r, ids, op == "fuseStone")
				case "oneKeyCompound":
					props, err := integer("propCnt")
					if err != nil {
						return nil, err
					}
					count, err := integer("count")
					if err != nil {
						return nil, err
					}
					cont, ok := obj["isFailContinue"].(bool)
					ban, valid := obj["banSameColor"].(bool)
					if !ok || !valid {
						return nil, gameplay.Deny("invalid rune compound flags")
					}
					return m.Context.Engine.OneKeyCompoundRune(r, props, count, cont, ban)
				case "unlockBox", "unlockTiled", "changeTotem":
					box, err := integer("boxTid")
					if err != nil {
						return nil, err
					}
					if op == "unlockBox" {
						return map[string]any{}, m.Context.Engine.UnlockRuneBox(r, box)
					}
					name := "tiledId"
					if op == "changeTotem" {
						name = "totemTid"
					}
					id, err := integer(name)
					if err != nil {
						return nil, err
					}
					if op == "unlockTiled" {
						return map[string]any{}, m.Context.Engine.UnlockRuneTiled(r, box, id)
					}
					return map[string]any{}, m.Context.Engine.ChangeRuneTotem(r, box, id)
				default:
					id, err := integer("stoneId")
					if err != nil {
						return nil, err
					}
					switch op {
					case "refreshStone":
						return m.Context.Engine.RefreshRuneStone(r, id)
					case "replaceStoneProp":
						return map[string]any{}, m.Context.Engine.ReplaceRuneStoneProp(r, id)
					case "unloadStone":
						return map[string]any{}, m.Context.Engine.UnloadRuneStone(r, id)
					case "lockStone":
						lock, ok := obj["lock"].(bool)
						if !ok {
							return nil, gameplay.Deny("invalid rune lock")
						}
						return map[string]any{}, m.Context.Engine.LockRuneStone(r, id, lock)
					default:
						box, err := integer("boxTid")
						if err != nil {
							return nil, err
						}
						target, err := integer("targetTiledId")
						if err != nil {
							return nil, err
						}
						return map[string]any{}, m.Context.Engine.InlayRuneStone(r, id, box, target)
					}
				}
			})
		})
	}
}
