package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// UseResearchSpeedUp follows item effect 6: arg1 selects Tech/Mastery/Craft.
func (e *Engine) UseResearchSpeedUp(r *storage.Role, id, count int64, targets, counts []int64) (int64, error) {
	item := e.Config.Get("Item", id)
	if item == nil || item.N("effect") != 6 || count < 1 || count > maxConsumableCount || len(targets) != 1 || len(counts) != 0 || targets[0] < 0 || targets[0] >= int64(len(unionAidSchemas)) {
		return 0, Deny("invalid research speed-up")
	}
	if limit := item.N("batch_use_limit"); limit > 0 && count > limit {
		return 0, Deny("consumable batch limit")
	}
	p := item.A("effect_param")
	if len(p) != 1 || gameconfig.Number(p[0]) <= 0 || gameconfig.Number(p[0]) > 9007199254740991/count {
		return 0, Deny("invalid speed-up duration")
	}
	s := unionAidSchemas[targets[0]]
	remaining := Get(r, s.end) - e.Sec()
	if e.Config.Get(s.table, Get(r, s.tid)) == nil || remaining <= 0 {
		return 0, Deny("no active research")
	}
	seconds := gameconfig.Number(p[0])
	if count > (remaining+seconds-1)/seconds {
		return 0, Deny("excess research speed-up items")
	}
	if err := Spend(r, id, count); err != nil {
		return 0, err
	}
	reduced := seconds * count
	if reduced > remaining {
		reduced = remaining
	}
	r.Set(s.end, Get(r, s.end)-reduced)
	return reduced, nil
}
