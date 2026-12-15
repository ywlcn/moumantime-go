package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) holyStars(id int64) []gameconfig.Row {
	var rows []gameconfig.Row
	for _, row := range e.Config.Tables["HolyPetStar"] {
		if row.N("belong") == id {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].N("tid") < rows[j].N("tid") })
	return rows
}

func (e *Engine) holyPet(r *storage.Role, id int64, owned bool) (gameconfig.Row, error) {
	p := e.Config.Get("Pet", id)
	if p == nil || !p.B("holy") || Get(r, Key(2004, 970)) == 0 || owned && Get(r, Key(1071, id)) == 0 {
		return nil, Deny("holy pet unavailable")
	}
	return p, nil
}

// Each star level is derived from the round-robin count used by the client.
func (e *Engine) holyCount(r *storage.Role, id int64) ([]gameconfig.Row, int64, error) {
	rows := e.holyStars(id)
	count := Get(r, Key(48071, id))
	if len(rows) == 0 || count < 0 || count > int64(len(rows))*e.Config.Constants.N("HOLY_PET_STAR_LIMIT") {
		return nil, 0, Deny("invalid holy constellation count")
	}
	for i, row := range rows {
		want := count / int64(len(rows))
		if int64(i) < count%int64(len(rows)) {
			want++
		}
		if Get(r, Key(46071, row.N("tid"))) != want {
			return nil, 0, Deny("inconsistent holy constellation state")
		}
	}
	return rows, count, nil
}

func (e *Engine) UpgradeHolyPet(r *storage.Role, id int64) error {
	pet, err := e.holyPet(r, id, false)
	if err != nil {
		return err
	}
	rows, count, err := e.holyCount(r, id)
	if err != nil {
		return err
	}
	// The UI awakens after the first complete round, before further upgrades.
	if Get(r, Key(1071, id)) == 0 && count >= int64(len(rows)) {
		return Deny("awaken holy pet first")
	}
	row := rows[count%int64(len(rows))]
	lv := Get(r, Key(46071, row.N("tid")))
	if lv >= e.Config.Constants.N("HOLY_PET_STAR_LIMIT") {
		return Deny("holy constellation maximum")
	}
	cost, err := e.CurveValue(row.N("lv_cost"), lv+1)
	if err != nil {
		return err
	}
	if cost <= 0 || pet.N("holy_star_cost") <= 0 {
		return Deny("invalid holy constellation cost")
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	if err = Spend(r, pet.N("holy_star_cost"), cost); err != nil {
		return err
	}
	r.Set(Key(46071, row.N("tid")), lv+1)
	r.Set(Key(48071, id), count+1)
	return nil
}

func (e *Engine) UnlockHolyPet(r *storage.Role, id int64) error {
	if _, err := e.holyPet(r, id, false); err != nil {
		return err
	}
	if Get(r, Key(1071, id)) != 0 {
		return nil
	}
	rows, count, err := e.holyCount(r, id)
	if err != nil {
		return err
	}
	if count != int64(len(rows)) {
		return Deny("holy constellations incomplete")
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	// Client exposes no separate card cost at awakening; constellation material
	// has already been paid during the nine starUpHoly operations.
	r.Set(Key(1071, id), true)
	return nil
}

func (e *Engine) BindHolyPet(r *storage.Role, holy, target int64) error {
	p, err := e.holyPet(r, holy, true)
	if err != nil {
		return err
	}
	if target == 0 {
		if err = e.SettleProduction(r); err != nil {
			return err
		}
		r.Set(Key(47071, holy), 0)
		return nil
	}
	allowed := false
	for _, v := range p.A("follower") {
		if gameconfig.Number(v) == target {
			allowed = true
		}
	}
	t := e.Config.Get("Pet", target)
	if !allowed || t == nil || t.B("holy") || Get(r, Key(1071, target)) == 0 {
		return Deny("pet cannot form holy contract")
	}
	for _, row := range e.Config.Tables["Pet"] {
		if row.B("holy") && row.N("tid") != holy && Get(r, Key(47071, row.N("tid"))) == target {
			return Deny("pet already contracted")
		}
	}
	for _, row := range e.Config.Tables["PetSlot"] {
		if Get(r, Key(13071, row.N("tid"))) == target {
			return Deny("release pet formation before contract")
		}
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	// The client builds its reverse map from holy->follower, not from a second
	// persisted follower->holy entry.
	r.Set(Key(47071, holy), target)
	return nil
}

func (e *Engine) ResetHolyPet(r *storage.Role, id int64) (*Award, error) {
	pet, err := e.holyPet(r, id, true)
	if err != nil {
		return nil, err
	}
	lv := Get(r, Key(33071, id))
	if lv < 0 || lv > e.Config.Constants.N("HOLY_PET_EVOLVE_LIMIT") {
		return nil, Deny("invalid holy evolution")
	}
	refund := int64(0)
	for i := range pet.A("rise_skills") {
		part := id*10 + int64(i) + 1
		level := Get(r, Key(32071, part))
		if level < 0 || level > e.Config.Constants.N("HOLY_PET_RISE_LV_LIMIT") {
			return nil, Deny("invalid holy rise level")
		}
		for n := int64(1); n <= level; n++ {
			v, e2 := e.CurveValue(pet.N("rise_cost"), n)
			if e2 != nil {
				return nil, e2
			}
			if v < 0 || refund > 9007199254740991-v {
				return nil, Deny("holy refund overflow")
			}
			refund += v
		}
	}
	for n := int64(1); n <= lv; n++ {
		row := e.petEvolve(id, n)
		costs := row.A("cost_items")
		if row == nil || len(costs) != 1 {
			return nil, Deny("unsupported holy evolution refund")
		}
		pair, ok := costs[0].([]any)
		if !ok || len(pair) != 2 || gameconfig.Number(pair[0]) != e.Config.Constants.N("PET_RISE_COST") {
			return nil, Deny("invalid holy evolution refund")
		}
		v := gameconfig.Number(pair[1])
		if v <= 0 || refund > 9007199254740991-v {
			return nil, Deny("holy refund overflow")
		}
		refund += v
	}
	a := NewAward()
	if refund == 0 {
		return a, nil
	}
	fees := e.Config.Constants.A("HOLY_PET_RESET_COST_COUNT")
	if len(fees) == 0 {
		return nil, Deny("missing holy reset fee")
	}
	fee := gameconfig.Number(fees[min(lv, int64(len(fees)-1))])
	if fee < 0 {
		return nil, Deny("invalid holy reset fee")
	}
	if err = e.SettleProduction(r); err != nil {
		return nil, err
	}
	if err = Spend(r, 101000, fee); err != nil {
		return nil, err
	}
	for i := range pet.A("rise_skills") {
		r.Set(Key(32071, id*10+int64(i)+1), 0)
	}
	r.Set(Key(33071, id), 0)
	if err = e.Grant(r, a, e.Config.Constants.N("PET_RISE_COST"), refund); err != nil {
		return nil, err
	}
	return a, nil
}

// ValidatePetHolyFormation enforces the same holy/follower exclusion as the
// client's checkHolyBindOfMe for both ordinary and holy formation changes.
func (e *Engine) ValidatePetHolyFormation(r *storage.Role, id, slot int64) error {
	pet := e.Config.Get("Pet", id)
	if pet == nil || Get(r, Key(1071, id)) == 0 {
		return Deny("pet unavailable")
	}
	if pet.B("holy") {
		if _, _, err := e.holyCount(r, id); err != nil {
			return err
		}
	}
	for _, row := range e.Config.Tables["PetSlot"] {
		sid := row.N("tid")
		other := Get(r, Key(13071, sid))
		if sid == slot || other == 0 || other == id {
			continue
		}
		if pet.B("holy") && Get(r, Key(47071, id)) == other || e.Config.Get("Pet", other).B("holy") && Get(r, Key(47071, other)) == id {
			return Deny("holy pet and contracted pet cannot be deployed together")
		}
	}
	return nil
}
