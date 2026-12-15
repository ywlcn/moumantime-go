package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// The local qualifier has no normalisation: battle uses the real formation.
// Consequently after is absent and no synthetic capped power is advertised.
func (e *Engine) SkyBattleBalance(r *storage.Role, activity int64) (any, error) {
	if activity != 805 || !e.SkyBattlePublished(r) {
		return nil, Deny("sky battle balance unavailable")
	}
	age := e.Config.Get("Leader", Get(r, 5001)).N("leader_age")
	if age <= 0 {
		return nil, Deny("sky battle leader age unavailable")
	}
	giants := []map[string]any{}
	maxLv := int64(0)
	for _, row := range e.Config.Tables["Giant"] {
		id := row.N("tid")
		if Get(r, Key(1022, id)) <= 0 {
			continue
		}
		g, err := e.combatGiant(r, id, 1)
		if err != nil {
			return nil, err
		}
		level := Get(r, Key(2022, id))
		limit := e.Config.Get("GiantBreakThrough", Get(r, Key(3022, id))).N("need_level")
		maxLv = max(maxLv, limit)
		giants = append(giants, map[string]any{"giantId": id, "lv": level, "power": g.Power})
	}
	sort.Slice(giants, func(i, j int) bool { return giants[i]["giantId"].(int64) < giants[j]["giantId"].(int64) })
	return map[string]any{"before": map[string]any{"age": age, "maxLv": maxLv, "giantList": giants, "addition": map[string]any{"fixAttack": int64(0), "fixHp": int64(0), "percentAttack": int64(0), "percentHp": int64(0)}}}, nil
}
func (e *Engine) SkyBattleSuppressAck(r *storage.Role, id, value int64) error {
	if id != Key(8329, 805) || value != 1 || !e.SkyBattlePublished(r) {
		return Deny("invalid sky suppression acknowledgement")
	}
	r.Set(id, true)
	return nil
}
