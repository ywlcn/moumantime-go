package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const TreasureKey = "treasure:equipment"

type TreasureProp struct {
	EffectID     int64 `json:"effectId" msgpack:"effectId"`
	Value        int64 `json:"value" msgpack:"value"`
	TempEffectID int64 `json:"tempEffectId" msgpack:"tempEffectId"`
	TempValue    int64 `json:"tempValue" msgpack:"tempValue"`
}
type TreasureSpecial struct {
	SpecialEffectID int64 `json:"specialEffectId" msgpack:"specialEffectId"`
}
type TreasureInfo struct {
	ID               int64                     `json:"id" msgpack:"id"`
	Tid              int64                     `json:"tid" msgpack:"tid"`
	Star             int64                     `json:"star" msgpack:"star"`
	GiantID          int64                     `json:"giantId" msgpack:"giantId"`
	PropGuaranteeCnt int64                     `json:"propGuaranteeCnt" msgpack:"propGuaranteeCnt"`
	PropMap          map[int64]TreasureProp    `json:"propMap" msgpack:"propMap"`
	SpecialEffectMap map[int64]TreasureSpecial `json:"specialEffectMap" msgpack:"specialEffectMap"`
}
type treasureState struct {
	Items map[int64]TreasureInfo `json:"items"`
	Day   int64                  `json:"day"`
}
type TreasureDraw struct {
	TreasureInfoList []TreasureInfo `json:"treasureInfoList" msgpack:"treasureInfoList"`
	DiscomposeIDList []int64        `json:"discomposeIdList" msgpack:"discomposeIdList"`
	Award            *Award         `json:"award" msgpack:"award"`
}
type TreasureWear struct{ ID, GiantID int64 }

func treasureRead(r *storage.Role) (treasureState, error) {
	s, err := readPrivate[treasureState](r, TreasureKey)
	if s.Items == nil {
		s.Items = map[int64]TreasureInfo{}
	}
	return s, err
}
func (e *Engine) TreasureSnapshot(r *storage.Role) ([]TreasureInfo, error) {
	s, err := treasureRead(r)
	if err != nil {
		return nil, err
	}
	out := make([]TreasureInfo, 0, len(s.Items))
	for _, v := range s.Items {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Called by Engine.Grant for Item.type=42. The role transaction also commits
// the instance inventory; inventory vouchers are never substituted for copies.
func (e *Engine) GrantTreasure(r *storage.Role, award *Award, tid, count int64) error {
	if count < 0 || count > 200 {
		return Deny("invalid treasure reward count")
	}
	s, err := treasureRead(r)
	if err != nil {
		return err
	}
	if len(s.Items)+int(count) > 20000 {
		return Deny("treasure inventory limit")
	}
	for i := int64(0); i < count; i++ {
		if _, err := e.treasureCreate(r, &s, tid); err != nil {
			return err
		}
	}
	if count > 0 {
		// Original awardToAttr maps type42 to ITEM_COUNT for presentation only;
		// actual owned instances remain in TreasureKey and arrive through pushes.
		award.IDs = append(award.IDs, Key(13005, tid))
		award.Counts = append(award.Counts, count)
	}
	return writePrivate(r, TreasureKey, s)
}

// Reset the exact client counters on its UTC+8 calendar. The reset marker is
// private so clients cannot select an earlier day through attr.change requests.
func (e *Engine) TreasureDaily(r *storage.Role) error {
	if Get(r, Key(2004, 5103)) == 0 && len(r.Data[TreasureKey]) == 0 {
		return nil
	}
	s, err := treasureRead(r)
	if err != nil {
		return err
	}
	day := (e.Sec() + 28800) / 86400
	if s.Day != day {
		s.Day = day
		r.Set(5143, 0)
		r.Set(6143, 0)
		return writePrivate(r, TreasureKey, s)
	}
	return nil
}
func (e *Engine) treasureStar(quality, star int64) gameconfig.Row {
	for _, v := range e.Config.Tables["TreasureStarUp"] {
		if v.N("quality") == quality && v.N("starLevel") == star {
			return v
		}
	}
	return nil
}
func (e *Engine) treasureUnits(t TreasureInfo) int64 {
	q := e.Config.Get("Treasure", t.Tid).N("quality")
	n := int64(1)
	for _, v := range e.Config.Tables["TreasureStarUp"] {
		if v.N("quality") == q && v.N("starLevel") <= t.Star {
			n += v.N("needCount")
		}
	}
	return n
}
func treasureItem(s treasureState, id int64) (TreasureInfo, error) {
	t, ok := s.Items[id]
	if !ok {
		return t, Deny("treasure not owned")
	}
	return t, nil
}
func (e *Engine) treasureSlot(t TreasureInfo, slot int64) gameconfig.Row {
	q := e.Config.Get("Treasure", t.Tid).N("quality")
	for _, v := range e.Config.Tables["TreasurePropSlot"] {
		if v.N("quality") == q && v.N("slot") == slot {
			return v
		}
	}
	return nil
}
func (e *Engine) treasurePoolProp(pool int64) (TreasureProp, error) {
	return e.treasurePoolPropMinimum(pool, 0)
}
func (e *Engine) treasurePoolPropMinimum(pool, minimum int64) (TreasureProp, error) {
	p := e.Config.Get("TreasurePropPool", pool)
	qs, ws := p.A("draw_quality"), p.A("draw_weight")
	quality, err := treasurePick(qs, ws)
	if err != nil {
		return TreasureProp{}, err
	}
	quality = max(quality, minimum)
	rows := []gameconfig.Row{}
	for _, v := range e.Config.Tables["TreasurePropItem"] {
		if v.N("quality") == quality {
			rows = append(rows, v)
		}
	}
	if len(rows) == 0 {
		return TreasureProp{}, Deny("empty treasure property pool")
	}
	i, err := randomBelow(int64(len(rows)))
	if err != nil {
		return TreasureProp{}, err
	}
	v := rows[i]
	a := v.A("show_range")
	if len(a) != 2 {
		return TreasureProp{}, Deny("invalid treasure property range")
	}
	lo, hi := gameconfig.Number(a[0]), gameconfig.Number(a[1])
	if lo < 0 || hi < lo {
		return TreasureProp{}, Deny("invalid treasure property range")
	}
	n, err := randomBelow(hi - lo + 1)
	return TreasureProp{EffectID: v.N("tid"), Value: lo + n}, err
}
func treasurePick(ids, weights []any) (int64, error) {
	if len(ids) == 0 || len(ids) != len(weights) {
		return 0, Deny("invalid treasure weight configuration")
	}
	total := int64(0)
	for _, w := range weights {
		n := gameconfig.Number(w)
		if n < 0 || total > 9007199254740991-n {
			return 0, Deny("invalid treasure weight")
		}
		total += n
	}
	if total <= 0 {
		return 0, Deny("empty treasure weight")
	}
	n, err := randomBelow(total)
	if err != nil {
		return 0, err
	}
	for i, w := range weights {
		n -= gameconfig.Number(w)
		if n < 0 {
			return gameconfig.Number(ids[i]), nil
		}
	}
	return 0, Deny("invalid treasure choice")
}

// The v556 client supplies display weights. They are the explicit local lottery
// policy; the original server's private pool/guarantee algorithm is unavailable.
func (e *Engine) treasureCreate(r *storage.Role, s *treasureState, tid int64) (TreasureInfo, error) {
	row := e.Config.Get("Treasure", tid)
	if row == nil || row.N("unlockDay") > e.ServerOpenDay(r) {
		return TreasureInfo{}, Deny("treasure unavailable")
	}
	id := Get(r, 7143) + 1
	if id <= 0 || id > 9007199254740991 {
		return TreasureInfo{}, Deny("treasure sequence exhausted")
	}
	t := TreasureInfo{ID: id, Tid: tid, PropMap: map[int64]TreasureProp{}, SpecialEffectMap: map[int64]TreasureSpecial{}}
	for _, slot := range e.Config.Tables["TreasurePropSlot"] {
		if slot.N("quality") == row.N("quality") && slot.N("unlock_star") == 0 {
			p, err := e.treasurePoolProp(row.N("propPool"))
			if err != nil {
				return t, err
			}
			t.PropMap[slot.N("slot")] = p
		}
	}
	ids, weights := []any{}, []any{}
	for _, v := range e.Config.Tables["TreasureEffectItem"] {
		if v.N("pool") == row.N("effectPool") {
			ids = append(ids, v.N("tid"))
			weights = append(weights, v.N("weight"))
		}
	}
	// Local policy: one weighted effect per instance; no invented hidden chance.
	if len(ids) > 0 {
		id, err := treasurePick(ids, weights)
		if err != nil {
			return t, err
		}
		t.SpecialEffectMap[1] = TreasureSpecial{SpecialEffectID: id}
		if e.Config.Get("TreasureEffectItem", id).N("giantId") > 0 {
			r.Set(23143, true)
		}
	}
	r.Set(7143, id)
	r.Set(Key(15143, tid), Get(r, Key(15143, tid))+1)
	r.Set(Key(18143, tid), id)
	s.Items[id] = t
	return t, nil
}
func (e *Engine) treasureDetach(r *storage.Role, s *treasureState, id int64) {
	t := s.Items[id]
	if t.GiantID > 0 && Get(r, Key(40022, t.GiantID)) == id {
		r.Set(Key(40022, t.GiantID), 0)
	}
	t.GiantID = 0
	s.Items[id] = t
}
func (e *Engine) treasureRemove(r *storage.Role, s *treasureState, id int64) {
	e.treasureDetach(r, s, id)
	delete(s.Items, id)
	r.Set(Key(22143, id), false)
}
func (e *Engine) TreasureDrawEquipment(r *storage.Role, op string, id, count int64, ad, auto bool) (*TreasureDraw, error) {
	if Get(r, Key(2004, 5103)) == 0 || count < 1 || count > 200 {
		return nil, Deny("invalid treasure draw")
	}
	if auto && Get(r, 3143) < e.Config.Constants.N("TREASURE_AUTO_APART_UNLOCK") {
		return nil, Deny("automatic treasure recycling locked")
	}
	s, err := treasureRead(r)
	if err != nil {
		return nil, err
	}
	day := (e.Sec() + 28800) / 86400
	if s.Day != day {
		s.Day = day
		r.Set(5143, 0)
		r.Set(6143, 0)
	}
	ids, weights := []any{}, []any{}
	if op == "forge" {
		b := e.Config.Get("TreasureBuild", id)
		if b == nil || count > e.Config.Constants.N("TREASURE_BUILD_BATCH_LIMIT") {
			return nil, Deny("invalid treasure forge")
		}
		ids, weights = b.A("build_item"), b.A("show_weight")
		if len(ids) == 1 && Get(r, Key(2004, 5106)) == 0 {
			return nil, Deny("treasure paper forging locked")
		}
		for _, raw := range ids {
			row := e.Config.Get("Treasure", gameconfig.Number(raw))
			if row == nil || row.N("unlockDay") > e.ServerOpenDay(r) {
				return nil, Deny("treasure forge not open")
			}
		}
		costs := map[int64]int64{id: b.N("cost_count") * count}
		for _, raw := range b.A("sub_items") {
			a, ok := raw.([]any)
			if !ok || len(a) != 2 {
				return nil, Deny("invalid treasure forging cost")
			}
			costs[gameconfig.Number(a[0])] += gameconfig.Number(a[1]) * count
		}
		for item, n := range costs {
			if n <= 0 || Get(r, Key(13005, item)) < n {
				return nil, Deny("insufficient forging materials")
			}
		}
		for item, n := range costs {
			if err := Spend(r, item, n); err != nil {
				return nil, err
			}
		}
	} else if op == "grub" {
		if (count != 1 && count != e.Config.Constants.N("TREASURE_BATCH")) || Get(r, 5143)+count > e.Config.Constants.N("TREASURE_LUCK_DAY_LIMIT") {
			return nil, Deny("treasure draw limit")
		}
		if ad {
			if count != 1 || Get(r, 6143) >= e.Config.Constants.N("TREASURE_LUCK_AD_CNT") {
				return nil, Deny("treasure ad limit")
			}
			r.Set(6143, Get(r, 6143)+1)
		} else if err := Spend(r, e.Config.Constants.N("TREASURE_DRAW_ITEM"), count); err != nil {
			return nil, err
		}
		for _, rate := range e.Config.Tables["TreasureRate"] {
			ids = append(ids, rate.N("quality"))
			weights = append(weights, rate.N("show_rate"))
		}
		r.Set(3143, Get(r, 3143)+count)
		r.Set(5143, Get(r, 5143)+count)
	} else {
		return nil, Deny("invalid treasure production")
	}
	if len(s.Items)+int(count) > 20000 {
		return nil, Deny("treasure inventory limit")
	}
	out := &TreasureDraw{TreasureInfoList: []TreasureInfo{}, DiscomposeIDList: []int64{}, Award: NewAward()}
	for n := int64(0); n < count; n++ {
		tid, err := treasurePick(ids, weights)
		if err != nil {
			return nil, err
		}
		if op == "grub" {
			quality := tid
			if Get(r, 4143)+1 >= e.Config.Constants.N("TREASURE_LUCK_PROTECT_CNT") {
				quality = max(quality, e.Config.Constants.N("TREASURE_LUCK_PROTECT_QUALITY"))
			}
			choices := []int64{}
			for _, row := range e.Config.Tables["Treasure"] {
				if row.N("quality") == quality && row.N("unlockDay") <= e.ServerOpenDay(r) {
					choices = append(choices, row.N("tid"))
				}
			}
			if len(choices) == 0 {
				return nil, Deny("no available treasure in draw quality")
			}
			i, err := randomBelow(int64(len(choices)))
			if err != nil {
				return nil, err
			}
			tid = choices[i]
			if quality >= e.Config.Constants.N("TREASURE_LUCK_PROTECT_QUALITY") {
				r.Set(4143, 0)
			} else {
				r.Set(4143, Get(r, 4143)+1)
			}
		}
		t, err := e.treasureCreate(r, &s, tid)
		if err != nil {
			return nil, err
		}
		if op == "forge" && e.Config.Get("Treasure", tid).N("quality") == 6 {
			forged := Get(r, Key(19143, tid)) + 1
			r.Set(Key(19143, tid), forged)
			r.Set(21143, Get(r, 21143)+1)
			period := e.Config.Constants.N("TREASURE_RED_FORGE_PROTECT_CNT")
			if period <= 0 {
				return nil, Deny("invalid red treasure guarantee")
			}
			credit := Get(r, Key(20143, tid))
			if forged%period == 0 || credit > 0 {
				exclusive, weights := []any{}, []any{}
				for _, v := range e.Config.Tables["TreasureEffectItem"] {
					if v.N("pool") == e.Config.Get("Treasure", tid).N("effectPool") && v.B("exclusive") {
						exclusive = append(exclusive, v.N("tid"))
						weights = append(weights, v.N("weight"))
					}
				}
				if len(exclusive) > 0 {
					id, err := treasurePick(exclusive, weights)
					if err != nil {
						return nil, err
					}
					t.SpecialEffectMap[1] = TreasureSpecial{SpecialEffectID: id}
					s.Items[t.ID] = t
					r.Set(23143, true)
				}
				if credit > 0 {
					r.Set(Key(20143, tid), credit-1)
				}
			}
		}
		out.TreasureInfoList = append(out.TreasureInfoList, t)
		if auto && e.Config.Get("Treasure", tid).N("quality") <= e.Config.Constants.N("TREASURE_AUTO_APART_QUALITY") {
			if err := e.GrantPairs(r, out.Award, e.Config.Get("TreasureQuality", e.Config.Get("Treasure", tid).N("quality")).A("break_awards")); err != nil {
				return nil, err
			}
			e.treasureRemove(r, &s, t.ID)
			out.DiscomposeIDList = append(out.DiscomposeIDList, t.ID)
		}
	}
	if err := writePrivate(r, TreasureKey, s); err != nil {
		return nil, err
	}
	if op == "grub" {
		if err := e.astrologyTaskEvent(r, 359, count); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (e *Engine) TreasureWearEquipment(r *storage.Role, wear []TreasureWear) ([]TreasureInfo, error) {
	if Get(r, Key(2004, 5103)) == 0 || len(wear) == 0 || len(wear) > 25 {
		return nil, Deny("invalid treasure equipment batch")
	}
	s, err := treasureRead(r)
	if err != nil {
		return nil, err
	}
	seenIDs, seenGiants := map[int64]bool{}, map[int64]bool{}
	for _, w := range wear {
		t, err := treasureItem(s, w.ID)
		if err != nil {
			return nil, err
		}
		if !e.treasureSupported(t) {
			return nil, Deny("treasure combat effect not supported")
		}
		if seenIDs[w.ID] || seenGiants[w.GiantID] || Get(r, Key(1022, w.GiantID)) == 0 || e.Config.Get("Giant", w.GiantID) == nil {
			return nil, Deny("invalid treasure wearer")
		}
		seenIDs[w.ID] = true
		seenGiants[w.GiantID] = true
	}
	changed := map[int64]bool{}
	for _, w := range wear {
		for id, t := range s.Items {
			if id == w.ID || t.GiantID == w.GiantID {
				e.treasureDetach(r, &s, id)
				changed[id] = true
			}
		}
	}
	for _, w := range wear {
		t := s.Items[w.ID]
		t.GiantID = w.GiantID
		s.Items[w.ID] = t
		r.Set(Key(40022, w.GiantID), w.ID)
	}
	out := []TreasureInfo{}
	for id := range changed {
		out = append(out, s.Items[id])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, writePrivate(r, TreasureKey, s)
}

// takeOff's id is a GIANT id in the original client, not an equipment instance.
func (e *Engine) TreasureTakeOff(r *storage.Role, giant int64) (TreasureInfo, error) {
	s, err := treasureRead(r)
	if err != nil {
		return TreasureInfo{}, err
	}
	id := Get(r, Key(40022, giant))
	t, err := treasureItem(s, id)
	if err != nil || t.GiantID != giant {
		return t, Deny("giant has no treasure")
	}
	e.treasureDetach(r, &s, id)
	return s.Items[id], writePrivate(r, TreasureKey, s)
}
func (e *Engine) TreasureDiscompose(r *storage.Role, ids []int64, smelt bool) (*Award, error) {
	limit := e.Config.Constants.N("TREASURE_APART_LIMIT")
	if smelt {
		limit = e.Config.Constants.N("TREASURE_SMELT_LIMIT")
	}
	if Get(r, Key(2004, 5103)) == 0 || len(ids) < 1 || int64(len(ids)) > limit || (smelt && Get(r, Key(2004, 5108)) == 0) {
		return nil, Deny("invalid treasure recycling")
	}
	s, err := treasureRead(r)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		t, err := treasureItem(s, id)
		if err != nil {
			return nil, err
		}
		q := e.Config.Get("TreasureQuality", e.Config.Get("Treasure", t.Tid).N("quality"))
		if seen[id] || Get(r, Key(22143, id)) != 0 || (smelt && !q.B("can_smelt")) {
			return nil, Deny("treasure protected or cannot smelt")
		}
		seen[id] = true
	}
	a := NewAward()
	for _, id := range ids {
		t := s.Items[id]
		q := e.Config.Get("TreasureQuality", e.Config.Get("Treasure", t.Tid).N("quality"))
		field := "break_awards"
		units := e.treasureUnits(t)
		if smelt {
			field = "smelt_awards"
		}
		for _, raw := range q.A(field) {
			pair, ok := raw.([]any)
			if !ok || len(pair) != 2 {
				return nil, Deny("invalid treasure recycling reward")
			}
			if err := e.Grant(r, a, gameconfig.Number(pair[0]), gameconfig.Number(pair[1])*units); err != nil {
				return nil, err
			}
		}
		e.treasureRemove(r, &s, id)
	}
	return a, writePrivate(r, TreasureKey, s)
}
func (e *Engine) TreasureStarUp(r *storage.Role, id int64, ids []int64, stones int64) (TreasureInfo, error) {
	s, err := treasureRead(r)
	if err != nil {
		return TreasureInfo{}, err
	}
	t, err := treasureItem(s, id)
	if err != nil {
		return t, err
	}
	q := e.Config.Get("Treasure", t.Tid).N("quality")
	next := e.treasureStar(q, t.Star+1)
	if Get(r, Key(2004, 5103)) == 0 || next == nil || stones < 0 || stones > 10000 || len(ids) > 200 {
		return t, Deny("invalid treasure star upgrade")
	}
	stoneID := int64(0)
	if q == 5 {
		stoneID = 110601
	} else if q == 6 {
		stoneID = 110602
	}
	if stones > 0 && stoneID == 0 {
		return t, Deny("no substitute stone for this quality")
	}
	units := stones
	seen := map[int64]bool{id: true}
	for _, material := range ids {
		m, err := treasureItem(s, material)
		if err != nil {
			return t, err
		}
		if seen[material] || m.Tid != t.Tid || Get(r, Key(22143, material)) != 0 {
			return t, Deny("invalid treasure upgrade material")
		}
		seen[material] = true
		units += e.treasureUnits(m)
	}
	// A star consumes exact equivalent units; never silently destroy overpayment.
	if units != next.N("needCount") {
		return t, Deny("treasure star materials must match required units")
	}
	if err := Spend(r, stoneID, stones); err != nil {
		return t, err
	}
	for _, material := range ids {
		e.treasureRemove(r, &s, material)
	}
	t.Star++
	for _, slot := range e.Config.Tables["TreasurePropSlot"] {
		if slot.N("quality") == q && slot.N("unlock_star") == t.Star {
			p, err := e.treasurePoolProp(e.Config.Get("Treasure", t.Tid).N("propPool"))
			if err != nil {
				return t, err
			}
			t.PropMap[slot.N("slot")] = p
		}
	}
	s.Items[id] = t
	return t, writePrivate(r, TreasureKey, s)
}
func (e *Engine) TreasureRefine(r *storage.Role, id, slot int64, confirm bool) (TreasureInfo, error) {
	s, err := treasureRead(r)
	if err != nil {
		return TreasureInfo{}, err
	}
	t, err := treasureItem(s, id)
	if err != nil {
		return t, err
	}
	row := e.treasureSlot(t, slot)
	if Get(r, Key(2004, 5103)) == 0 || row == nil || t.Star < row.N("unlock_star") {
		return t, Deny("treasure property slot locked")
	}
	p := t.PropMap[slot]
	if confirm {
		if p.TempEffectID <= 0 {
			return t, Deny("no treasure refinement preview")
		}
		p.EffectID, p.Value = p.TempEffectID, p.TempValue
		p.TempEffectID, p.TempValue = 0, 0
	} else {
		quality := e.Config.Get("TreasureQuality", e.Config.Get("Treasure", t.Tid).N("quality"))
		items, counts := quality.A("cost_item"), quality.A("cost_count")
		if len(items) == 0 || len(items) != len(counts) {
			return t, Deny("invalid refinement cost")
		}
		for i, raw := range items {
			if err := Spend(r, gameconfig.Number(raw), gameconfig.Number(counts[i])); err != nil {
				return t, err
			}
		}
		minimum := int64(0)
		thresholds, qualityIDs := quality.A("refine_counts"), quality.A("refine_qualitys")
		if len(thresholds) == 0 || len(thresholds) != len(qualityIDs) || gameconfig.Number(thresholds[len(thresholds)-1]) <= 0 {
			return t, Deny("invalid refinement guarantee")
		}
		period := gameconfig.Number(thresholds[len(thresholds)-1])
		count := (t.PropGuaranteeCnt % period) + 1
		for i, raw := range thresholds {
			if count == gameconfig.Number(raw) {
				minimum = max(minimum, gameconfig.Number(qualityIDs[i]))
			}
		}
		n, err := e.treasurePoolPropMinimum(e.Config.Get("Treasure", t.Tid).N("propPool"), minimum)
		if err != nil {
			return t, err
		}
		// cfg556 contains a fixed first refinement roll for the tutorial.
		for i, raw := range e.Config.Constants.A("TREASURE_REFINE_SPECIAL_COUNT_LIST") {
			if gameconfig.Number(raw) == Get(r, 8143)+1 {
				ids, values := e.Config.Constants.A("TREASURE_REFINE_SPECIAL_EFFECT_ID_LIST"), e.Config.Constants.A("TREASURE_REFINE_SPECIAL_EFFECT_VALUE_LIST")
				if i >= len(ids) || i >= len(values) {
					return t, Deny("invalid refinement tutorial roll")
				}
				n.EffectID, n.Value = gameconfig.Number(ids[i]), gameconfig.Number(values[i])
			}
		}
		p.TempEffectID, p.TempValue = n.EffectID, n.Value
		t.PropGuaranteeCnt++
		r.Set(8143, Get(r, 8143)+1)
	}
	t.PropMap[slot] = p
	s.Items[id] = t
	return t, writePrivate(r, TreasureKey, s)
}

// Local inheritance exchanges progression (star and properties) between two
// copies of the same treasure. Identity, wearer and special rolls stay attached.
func (e *Engine) TreasureInherit(r *storage.Role, cur, selected int64) ([]TreasureInfo, error) {
	s, err := treasureRead(r)
	if err != nil {
		return nil, err
	}
	a, err := treasureItem(s, cur)
	if err != nil {
		return nil, err
	}
	b, err := treasureItem(s, selected)
	if err != nil {
		return nil, err
	}
	if Get(r, Key(2004, 5103)) == 0 || cur == selected || a.Tid != b.Tid || a.Star <= b.Star || Get(r, Key(22143, cur)) != 0 || Get(r, Key(22143, selected)) != 0 {
		return nil, Deny("invalid treasure inheritance")
	}
	if err := Spend(r, e.Config.Constants.N("TREASURE_TRANSFER_COST_ITEM"), e.Config.Constants.N("TREASURE_TRANSFER_COST_ITEM_COUNT")); err != nil {
		return nil, err
	}
	a.Star, b.Star = b.Star, a.Star
	a.PropMap, b.PropMap = b.PropMap, a.PropMap
	a.PropGuaranteeCnt, b.PropGuaranteeCnt = b.PropGuaranteeCnt, a.PropGuaranteeCnt
	s.Items[cur], s.Items[selected] = a, b
	return []TreasureInfo{a, b}, writePrivate(r, TreasureKey, s)
}
func (e *Engine) TreasureUpgradeCombine(r *storage.Role, tid int64) error {
	row := e.Config.Get("TreasureCombine", tid)
	lv := Get(r, Key(14143, tid)) + 1
	var next gameconfig.Row
	for _, v := range e.Config.Tables["TreasureCombineLv"] {
		if v.N("combine") == tid && v.N("lv") == lv {
			next = v
			break
		}
	}
	if Get(r, Key(2004, 5107)) == 0 || row == nil || next == nil || len(row.A("treasures")) != len(next.A("need_gets")) {
		return Deny("treasure combination unavailable")
	}
	for i, raw := range row.A("treasures") {
		id := gameconfig.Number(raw)
		if e.Config.Get("Treasure", id).N("unlockDay") > e.ServerOpenDay(r) || Get(r, Key(15143, id)) < gameconfig.Number(next.A("need_gets")[i]) {
			return Deny("treasure collection insufficient")
		}
	}
	r.Set(Key(14143, tid), lv)
	return nil
}
