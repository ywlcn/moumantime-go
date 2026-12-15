package gameplay

import "shiguang/pkg/storage"

func feastDefinition() ActivityDefinition {
	return activityDefinitionByID(854)
}
func decorateFeast(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	dc["md5"] = dc["md5"].(string) + "-feast-shop-v1"
	cc := dc["commonConfig"].(map[string]any)
	cc["paramConfig"] = []any{map[string]any{"param": "FEAST_OPEN_RANK_REWARD", "value": "1"}}
	for _, v := range cc["mallConfig"].([]any) {
		row := v.(map[string]any)["mallTempMsg"].(map[string]any)
		row["shopType"] = 318
		if id := row["id"].(int64); id >= 5 && id <= 7 {
			row["shopType"] = 319
			row["name"] = "赏味食肆兑换"
		}
	}
	for _, v := range cc["conditionConfig"].([]any) {
		v.(map[string]any)["extendParam"] = "1"
	}
}
func (e *Engine) FeastUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 854); err != nil {
		return err
	}
	base, tid := id%100000, id/100000
	switch base {
	case 6316:
		p, err := e.activityProgress(r, 854)
		if err != nil {
			return err
		}
		if value != 0 && (value != 854 || (!p.Tiers[1] && !p.Tiers[2])) {
			return Deny("batch planting preference locked")
		}
	case 15316:
		if value != 0 && value != 1 {
			return Deny("invalid banquet preference")
		}
	case 21316, 22316:
		if value != 0 && e.Config.Get("FeastOpen", value) == nil {
			return Deny("unknown banquet preference")
		}
	case 23316:
		if tid < 1 || tid > Get(r, 5316) || value < 0 || value > 1 {
			return Deny("invalid level popup preference")
		}
	case 24316:
		if tid < 2 || tid > 6 || value < 0 || value > 1 {
			return Deny("invalid banquet quality preference")
		}
	case 25316, 26316:
		if e.Config.Get("FeastOpen", tid) == nil || value < 0 || value > 1 {
			return Deny("invalid banquet seen preference")
		}
	default:
		return Deny("feast counter is authoritative")
	}
	if base == 23316 || base == 24316 || base == 25316 || base == 26316 {
		r.Set(id, value != 0)
	} else {
		r.Set(id, value)
	}
	return nil
}
