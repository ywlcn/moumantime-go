package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// The day stores real targets only. A revealed identity is private to the viewer.
func mobeiItemPlayer(p MobeiPlayer, a *MobeiActor) MobeiPlayer {
	if !a.Revealed[p.PlayerID] {
		p.PlayerID = 0
	}
	return p
}
func (e *Engine) mobeiUseItem(d *MobeiDay, registry *UnionRegistry, actor *storage.Role, roles map[string]*storage.Role, u, enemy *MobeiUnion, tid int64) (any, error) {
	if tid != 141101 && tid != 141102 && tid != 141103 {
		return nil, Deny("invalid mobei item")
	}
	c := d.Combat
	a := mobeiActor(c, actor.ID)
	if tid == 141103 {
		if _, ok := c.Teams[actor.ID]; !ok {
			return nil, Deny("mobei attacking lineup unavailable")
		}
		if _, ok := u.Players[actor.ID]; !ok {
			return nil, Deny("mobei signup required for pursuit buff")
		}
		if a.Pending != nil {
			return nil, Deny("resolve mobei preview before pursuit buff")
		}
		count := Get(actor, Key(5152, tid))
		cap := min(c.Rules.Fights, e.Config.Constants.N("MO_BEI_DE_BUFF_GOOD_BUFF_MAX_COUNT"))
		if count < 0 || a.Fights+count >= cap {
			return nil, Deny("mobei pursuit buff limit")
		}
		if err := Spend(actor, tid, 1); err != nil {
			return nil, err
		}
		actor.Set(Key(5152, tid), count+1)
		c.Versions[actor.ID]++
		return map[string]any{"playerInfo": map[string]any{}}, nil
	}
	for _, p := range mobeiSorted(enemy) {
		if p.HPCount <= 0 || p.CurHP <= 0 {
			continue
		}
		target := roles[enemy.Members[p.PlayerID].Account]
		if !mobeiValid(enemy, registry.Guilds[enemy.ID], target, roles, d.Day, d.Server) {
			continue
		}
		if tid == 141101 {
			if a.Revealed[p.PlayerID] {
				continue
			}
			if err := Spend(actor, tid, 1); err != nil {
				return nil, err
			}
			a.Revealed[p.PlayerID] = true
			return map[string]any{"playerInfo": p}, nil
		}
		count := mobeiDebuff(p)
		if count < 0 {
			return nil, Deny("invalid mobei debuff state")
		}
		if count >= e.Config.Constants.N("MO_BEI_DE_BUFF_MAX_COUNT") {
			continue
		}
		raw, err := json.Marshal(p.BuffList)
		if err != nil {
			return nil, err
		}
		var previous []map[string]any
		if err = json.Unmarshal(raw, &previous); err != nil {
			return nil, Deny("invalid mobei buff state")
		}
		buffs := []any{}
		for _, b := range previous {
			if gameconfig.Number(b["buffTid"]) != 141102 {
				buffs = append(buffs, b)
			}
		}
		if err := Spend(actor, tid, 1); err != nil {
			return nil, err
		}
		// Preserve any other real effects; this producer owns only the 141102 entry.
		// []any JSON storage decodes these small exact integers as float64. Keep
		// the immediate view identical to the next persisted snapshot for Diff.
		p.BuffList = append(buffs, map[string]any{"buffTid": float64(tid), "count": float64(count + 1)})
		enemy.Players[p.PlayerID] = p
		c.Versions[p.PlayerID]++
		return map[string]any{"playerInfo": mobeiItemPlayer(p, a)}, nil
	}
	return nil, Deny("mobei item has no eligible target")
}
