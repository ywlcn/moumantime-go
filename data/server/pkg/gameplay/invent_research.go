package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func inventContains(list []any, value int64) bool {
	for _, raw := range list {
		if gameconfig.Number(raw) == value {
			return true
		}
	}
	return false
}
func (e *Engine) rollInvention(r *storage.Role, p *InventProgress, blueprint int64, tradeable bool) (InventPublic, []int64, error) {
	item, bp := e.Config.Get("Item", blueprint), e.Config.Get("InventBlueprint", blueprint)
	quality := e.Config.Get("InventBlueprintQuality", item.N("quality"))
	if quality == nil || len(quality.A("quality")) != len(quality.A("invent_quality_weight")) {
		return InventPublic{}, nil, Deny("missing invention research quality")
	}
	pick, err := inventWeighted(quality.A("invent_quality_weight"))
	if err != nil {
		return InventPublic{}, nil, err
	}
	q := gameconfig.Number(quality.A("quality")[pick])
	pool := []gameconfig.Row{}
	weights := []any{}
	for _, row := range e.Config.Tables["Invent"] {
		if row.N("quality") == q && row.N("type") == bp.N("type") {
			pool = append(pool, row)
			weights = append(weights, row.N("weight"))
		}
	}
	if len(pool) == 0 {
		return InventPublic{}, nil, Deny("empty invention definition pool")
	}
	pick, err = inventWeighted(weights)
	if err != nil {
		return InventPublic{}, nil, err
	}
	definition := pool[pick]
	id, err := e.nextInventInstanceUID(r, p)
	if err != nil {
		return InventPublic{}, nil, err
	}
	v := InventPublic{ID: id, Tid: definition.N("tid"), State: 1, Tradeable: tradeable, PropList: []InventProp{}}
	// Local rule: one configured effect where this exact quality has effects.
	effects := []gameconfig.Row{}
	for _, row := range e.Config.Tables["InventEffect"] {
		if row.N("quality") == q {
			effects = append(effects, row)
		}
	}
	if len(effects) > 0 {
		n, er := randomBelow(int64(len(effects)))
		if er != nil {
			return v, nil, er
		}
		v.EffectID = effects[n].N("tid")
		v.Power = effects[n].N("power")
	}
	props := e.Config.Get("InventQuality", q)
	count, err := inventWeighted(props.A("count_weight"))
	if err != nil {
		return v, nil, err
	}
	count++
	seen := map[int64]bool{}
	score := make([]int64, 5)
	for i := 0; i < count; i++ {
		candidates := []gameconfig.Row{}
		weights := []any{}
		for _, row := range e.Config.Tables["InventProp"] {
			if row.N("quality") != q || seen[row.N("tid")] || !inventContains(props.A("prop_type"), row.N("type")) || len(row.A("invent_type_list")) > 0 && !inventContains(row.A("invent_type_list"), definition.N("type")) || len(row.A("slot_type_list")) > 0 && !inventContains(row.A("slot_type_list"), definition.N("slot_type")) {
				continue
			}
			candidates = append(candidates, row)
			weights = append(weights, row.N("weight"))
		}
		if len(candidates) == 0 {
			return v, nil, Deny("empty invention property pool")
		}
		index, er := inventWeighted(weights)
		if er != nil {
			return v, nil, er
		}
		row := candidates[index]
		seen[row.N("tid")] = true
		lo, hi := row.N("effect_value_min"), row.N("effect_value_max")
		if lo < 0 || hi < lo || hi-lo > 1000000000000 {
			return v, nil, Deny("invalid invention property range")
		}
		n, er := randomBelow(hi - lo + 1)
		if er != nil {
			return v, nil, er
		}
		value := lo + n
		if row.N("power_rate") < 0 || row.N("power_rate") > 0 && value > (9007199254740991-v.Power)/row.N("power_rate") {
			return v, nil, Deny("invention power overflow")
		}
		v.PropList = append(v.PropList, InventProp{Prop: row.N("tid"), Value: value})
		v.Power += value * row.N("power_rate")
		kind := row.N("type")
		if kind == 1 {
			score[0] += e.Config.Constants.N("INVENT_FIGHT_PROP_SCORE")
			values := e.Config.Constants.A("INVENT_FIGHT_PROP_QUALITY_SCORE")
			if q >= 2 && q-2 < int64(len(values)) {
				score[2] += gameconfig.Number(values[q-2])
			}
		} else {
			score[1] += e.Config.Constants.N("INVENT_WORK_PROP_SCORE")
			values := e.Config.Constants.A("INVENT_WORK_PROP_QUALITY_SCORE")
			if q >= 2 && q-2 < int64(len(values)) {
				score[3] += gameconfig.Number(values[q-2])
			}
		}
	}
	if v.EffectID != 0 {
		values := e.Config.Constants.A("INVENT_EFFECT_QUALITY_SCORE")
		if q >= 2 && q-2 < int64(len(values)) {
			score[4] += gameconfig.Number(values[q-2])
		}
	}
	// Five score buckets match the original InventScore types0..4. This local
	// scoring policy uses configured property/effect weights and offset limits.
	subtotal := int64(0)
	for _, n := range score {
		subtotal += n
	}
	offset := e.Config.Constants.A("INVENT_SCORE_OFFSET_RATE")
	if len(offset) != 2 {
		return v, nil, Deny("missing invention score offset")
	}
	lo, hi := gameconfig.Number(offset[0]), gameconfig.Number(offset[1])
	if hi < lo || lo < -1000 || hi > 1000 {
		return v, nil, Deny("invalid invention score offset")
	}
	delta, err := randomBelow(hi - lo + 1)
	if err != nil {
		return v, nil, err
	}
	score[4] += subtotal * (lo + delta) / 1000
	for _, n := range score {
		v.Score += n
	}
	v.Score = max(int64(0), v.Score)
	return v, score, nil
}

func (e *Engine) InventResearch(r *storage.Role, blueprint, count int64, tradeable bool) (any, error) {
	if err := e.inventAvailable(r); err != nil {
		return nil, err
	}
	bp := e.Config.Get("InventBlueprint", blueprint)
	if bp == nil || count < 1 || count > 50 || len(bp.A("research_cost_item")) != len(bp.A("research_cost_count")) {
		return nil, Deny("invalid invention research")
	}
	records, err := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if err != nil {
		return nil, err
	}
	if records == nil {
		records = map[int64]InventPublic{}
	}
	if int64(len(records))+count > Get(r, 6333) {
		return nil, Deny("invention warehouse full")
	}
	base := int64(14333)
	if tradeable {
		base = 15333
	}
	key := Key(base, blueprint)
	if Get(r, key) < count {
		return nil, Deny("owned invention blueprints insufficient")
	}
	for i, raw := range bp.A("research_cost_item") {
		cost := gameconfig.Number(bp.A("research_cost_count")[i])
		if cost < 0 || cost > 9007199254740991/count {
			return nil, Deny("invalid invention research cost")
		}
		if Get(r, Key(13005, gameconfig.Number(raw))) < cost*count {
			return nil, Deny("invention research materials insufficient")
		}
	}
	p, err := e.inventProgress(r)
	if err != nil {
		return nil, err
	}
	list := []any{}
	best, err := readPrivate[map[int64]InventPublic](r, InventBestKey)
	if err != nil {
		return nil, err
	}
	if best == nil {
		best = map[int64]InventPublic{}
	}
	for i := int64(0); i < count; i++ {
		v, scores, er := e.rollInvention(r, p, blueprint, tradeable)
		if er != nil {
			return nil, er
		}
		if _, exists := records[v.ID]; exists {
			return nil, Deny("invention instance collision")
		}
		records[v.ID] = v
		if old, ok := best[v.Tid]; !ok || v.Score > old.Score {
			best[v.Tid] = v
		}
		list = append(list, map[string]any{"invent": v, "scoreL": scores})
		r.Set(Key(11333, v.Tid), max(Get(r, Key(11333, v.Tid)), v.Score))
		if Get(r, Key(9333, v.Tid)) == 0 {
			r.Set(Key(10333, v.Tid), true)
		}
	}
	for i, raw := range bp.A("research_cost_item") {
		if err = Spend(r, gameconfig.Number(raw), gameconfig.Number(bp.A("research_cost_count")[i])*count); err != nil {
			return nil, err
		}
	}
	r.Set(key, Get(r, key)-count)
	if err = writePrivate(r, InventRecordsKey, records); err != nil {
		return nil, err
	}
	if err = writePrivate(r, InventBestKey, best); err != nil {
		return nil, err
	}
	if err = e.saveInventProgress(r, p); err != nil {
		return nil, err
	}
	return map[string]any{"list": list}, nil
}

func (e *Engine) InventDecompose(r *storage.Role, ids []int64, password string) (*Award, error) {
	if err := e.inventAvailable(r); err != nil {
		return nil, err
	}
	if err := e.InventAuthorize(r, password); err != nil {
		return nil, err
	}
	if len(ids) < 1 || len(ids) > 50 {
		return nil, Deny("invalid invention decomposition list")
	}
	records, err := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	rewards := map[int64]int64{}
	for _, id := range ids {
		v, ok := records[id]
		if !ok || seen[id] || v.ID != id || v.State != 1 || v.Locked {
			return nil, Deny("invention cannot be decomposed")
		}
		seen[id] = true
		quality := e.Config.Get("Invent", v.Tid).N("quality")
		var found gameconfig.Row
		for _, row := range e.Config.Tables["InventDecompose"] {
			if row.N("quality") == quality {
				found = row
				break
			}
		}
		if found == nil || found.N("award_item") <= 0 || found.N("count") <= 0 {
			return nil, Deny("missing invention decomposition prize")
		}
		rewards[found.N("award_item")] += found.N("count")
	}
	a := NewAward()
	for item, n := range rewards {
		if err = e.Grant(r, a, item, n); err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		delete(records, id)
	}
	if err = writePrivate(r, InventRecordsKey, records); err != nil {
		return nil, err
	}
	return a, nil
}
