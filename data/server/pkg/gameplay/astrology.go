package gameplay

import (
	"crypto/rand"
	"math"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const astrologyStateKey = "astrology:local:v1"

type astrologyState struct {
	Initialized bool
	Day         int64
	Pending     []int64
}
type AstrologyStepUp struct {
	AstrologyID int64 `json:"astrologyId" msgpack:"astrologyId"`
	PreLevel    int64 `json:"preLevel" msgpack:"preLevel"`
	CurLevel    int64 `json:"curLevel" msgpack:"curLevel"`
}
type AstrologyDrawResult struct {
	AstrologyIDList []int64           `json:"astrologyIdList" msgpack:"astrologyIdList"`
	ExpList         []int64           `json:"expList" msgpack:"expList"`
	StepUpList      []AstrologyStepUp `json:"stepUpList" msgpack:"stepUpList"`
}

func readAstrology(r *storage.Role) (*astrologyState, error) {
	s, err := readPrivate[*astrologyState](r, astrologyStateKey)
	if s == nil {
		s = &astrologyState{Pending: []int64{}}
	}
	if s.Pending == nil {
		s.Pending = []int64{}
	}
	return s, err
}

// grantAstrologyStar unlocks a constellation from mail/admin/quest rewards.
// Type69 items are ownership flags (Key 1320), never bag stock.
func (e *Engine) grantAstrologyStar(r *storage.Role, a *Award, id, n int64) error {
	row := e.Config.Get("Item", id)
	if row == nil || n < 1 || row.N("type") != 69 || row.N("effect") != 0 || row.N("duration_time") != 0 || e.Config.Get("Astrology", id) == nil {
		return Deny("invalid astrology star reward")
	}
	if Get(r, Key(1320, id)) > 0 {
		return nil
	}
	r.Set(Key(1320, id), true)
	a.IDs = append(a.IDs, Key(1320, id))
	a.Counts = append(a.Counts, 1)
	s, err := readAstrology(r)
	if err != nil {
		return err
	}
	if s.Initialized {
		for _, v := range s.Pending {
			if v == id {
				return nil
			}
		}
		s.Pending = append(s.Pending, id)
		r.Set(18320, true)
		return writePrivate(r, astrologyStateKey, s)
	}
	return nil
}
func (e *Engine) AstrologyProject(r *storage.Role) error {
	if err := e.astrologyTasks(r); err != nil {
		return err
	}
	s, err := readAstrology(r)
	if err != nil {
		return err
	}
	if !s.Initialized {
		return nil
	}
	day := (e.Sec() + 28800) / 86400
	if s.Day != day {
		s.Day = day
		r.Set(7320, 0)
		r.Set(8320, 0)
	}
	r.Set(18320, len(s.Pending) > 0)
	_, err = e.AstrologyPower(r)
	if err != nil {
		return err
	}
	return writePrivate(r, astrologyStateKey, s)
}
func (e *Engine) AstrologyEnter(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 5932)) == 0 {
		return nil, Deny("astrology locked")
	}
	s, err := readAstrology(r)
	if err != nil {
		return nil, err
	}
	if !s.Initialized {
		first := e.Config.Constants.N("ASTROLOGY_FIRST")
		if e.Config.Get("Astrology", first) == nil {
			return nil, Deny("astrology first config missing")
		}
		// Local v1 bootstrap only; condition998 is never treated as satisfied.
		if Get(r, Key(1320, first)) == 0 {
			r.Set(Key(1320, first), true)
			s.Pending = append(s.Pending, first)
		}
		s.Initialized = true
		s.Day = (e.Sec() + 28800) / 86400
		if Get(r, 9320) == 0 {
			r.Set(9320, 1)
		}
		if Get(r, 11320) == 0 {
			r.Set(11320, 1)
		}
		if err = writePrivate(r, astrologyStateKey, s); err != nil {
			return nil, err
		}
	}
	if err = e.AstrologyProject(r); err != nil {
		return nil, err
	}
	s, err = readAstrology(r)
	return map[string]any{"newlyUnlockedIdList": s.Pending}, err
}
func (e *Engine) AstrologyAcknowledge(r *storage.Role, ids []int64) error {
	s, err := readAstrology(r)
	if err != nil {
		return err
	}
	if !s.Initialized || len(ids) == 0 || len(ids) > len(e.Config.Tables["Astrology"]) {
		return Deny("invalid astrology acknowledgement")
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] || e.Config.Get("Astrology", id) == nil || Get(r, Key(1320, id)) == 0 {
			return Deny("unowned astrology acknowledgement")
		}
		seen[id] = true
		pending := false
		for _, v := range s.Pending {
			pending = pending || v == id
		}
		if !pending && Get(r, Key(17320, id)) == 0 {
			return Deny("astrology not presented")
		}
	}
	keep := []int64{}
	for _, v := range s.Pending {
		if !seen[v] {
			keep = append(keep, v)
		}
	}
	s.Pending = keep
	for _, id := range ids {
		r.Set(Key(17320, id), true)
	}
	r.Set(18320, len(keep) > 0)
	return writePrivate(r, astrologyStateKey, s)
}
func (e *Engine) astrologyReady(r *storage.Role) error {
	s, err := readAstrology(r)
	if err != nil {
		return err
	}
	if !s.Initialized || Get(r, Key(2004, 5932)) == 0 {
		return Deny("astrology not entered")
	}
	return e.AstrologyProject(r)
}
func (e *Engine) AstrologyDraw(r *storage.Role, id, count int64) (*AstrologyDrawResult, error) {
	if err := e.astrologyReady(r); err != nil {
		return nil, err
	}
	if count <= 0 || count > e.Config.Constants.N("ASTROLOGY_DRAW_COUNT_LIMIT") {
		return nil, Deny("invalid astrology count")
	}
	if count > 1 && Get(r, 6320) < e.Config.Constants.N("ASTROLOGY_DRAW_COUNT_UNLOCK") {
		return nil, Deny("astrology batch locked")
	}
	pool := []int64{}
	for _, row := range e.Config.Tables["Astrology"] {
		tid := row.N("tid")
		if Get(r, Key(1320, tid)) > 0 && Get(r, Key(16320, tid)) < row.N("max_exp") && (id == 0 || id == tid) {
			pool = append(pool, tid)
		}
	}
	if len(pool) == 0 {
		return nil, Deny("no eligible astrology")
	}
	free := int64(0)
	item := int64(173902)
	if id == 0 {
		item = 173901
		free = min(count, max(0, e.Config.Constants.N("ASTROLOGY_FREE_COUNT")-Get(r, 8320)))
	}
	if err := Spend(r, item, count-free); err != nil {
		return nil, err
	}
	out := &AstrologyDrawResult{AstrologyIDList: []int64{}, ExpList: []int64{}, StepUpList: []AstrologyStepUp{}}
	for n := int64(0); n < count; n++ {
		if len(pool) == 0 {
			return nil, Deny("astrology batch exceeds remaining capacity")
		}
		pick, err := rand.Int(rand.Reader, big.NewInt(int64(len(pool))))
		if err != nil {
			return nil, err
		}
		tid := pool[pick.Int64()]
		row := e.Config.Get("Astrology", tid)
		old := Get(r, Key(2320, tid))
		step := e.Config.Get("AstrologyStepLv", old)
		if step == nil || step.N("add_exp") <= 0 {
			return nil, Deny("invalid astrology step")
		}
		exp := min(step.N("add_exp"), row.N("max_exp")-Get(r, Key(16320, tid)))
		r.Set(Key(3320, tid), Get(r, Key(3320, tid))+exp)
		r.Set(Key(16320, tid), Get(r, Key(16320, tid))+exp)
		r.Set(Key(5320, tid), Get(r, Key(5320, tid))+1)
		cur := old
		for next := e.Config.Get("AstrologyStepLv", cur+1); next != nil && next.N("need_count") <= Get(r, Key(5320, tid)); next = e.Config.Get("AstrologyStepLv", cur+1) {
			cur++
		}
		r.Set(Key(2320, tid), cur)
		if cur != old {
			out.StepUpList = append(out.StepUpList, AstrologyStepUp{tid, old, cur})
		}
		out.AstrologyIDList = append(out.AstrologyIDList, tid)
		out.ExpList = append(out.ExpList, exp)
		if Get(r, Key(16320, tid)) >= row.N("max_exp") {
			for j, v := range pool {
				if v == tid {
					pool = append(pool[:j], pool[j+1:]...)
					break
				}
			}
		}
	}
	r.Set(8320, Get(r, 8320)+free)
	r.Set(6320, Get(r, 6320)+count)
	r.Set(7320, Get(r, 7320)+count)
	return out, nil
}
func (e *Engine) AstrologyLevel(r *storage.Role, id, skill int64) error {
	if err := e.astrologyReady(r); err != nil {
		return err
	}
	row := e.Config.Get("Astrology", id)
	if row == nil || Get(r, Key(1320, id)) == 0 {
		return Deny("astrology not owned")
	}
	valid := false
	for _, v := range row.A("skills") {
		valid = valid || gameconfig.Number(v) == skill
	}
	if !valid {
		return Deny("astrology skill mismatch")
	}
	cfg := e.Config.Get("AstrologySkill", skill)
	lv := Get(r, Key(4320, id*10000+skill))
	curve := e.Config.Get("ComLv", cfg.N("level_cost"))
	xs := curve.A("arg1s")
	if len(xs) == 0 || lv >= gameconfig.Number(xs[len(xs)-1]) {
		return Deny("astrology skill maximum")
	}
	if cfg.N("level_limit") != 0 {
		need, err := e.CurveValue(cfg.N("level_limit"), lv+1)
		if err != nil {
			return err
		}
		stars := int64(0)
		for _, g := range row.A("giant") {
			tid := gameconfig.Number(g)
			if Get(r, Key(1022, tid)) > 0 {
				stars += Get(r, Key(8022, tid))
			}
		}
		if stars < need {
			return Deny("astrology giant stars insufficient")
		}
	}
	if cfg.N("skill_limit") != 0 {
		need, err := e.CurveValue(cfg.N("skill_limit"), lv+1)
		if err != nil {
			return err
		}
		for _, v := range row.A("skills") {
			other := gameconfig.Number(v)
			if other != skill && Get(r, Key(4320, id*10000+other)) < need {
				return Deny("astrology prerequisite skill insufficient")
			}
		}
	}
	cost, err := e.CurveValue(cfg.N("level_cost"), lv+1)
	if err != nil {
		return err
	}
	if cost < 0 || Get(r, Key(3320, id)) < cost {
		return Deny("astrology experience insufficient")
	}
	r.Set(Key(3320, id), Get(r, Key(3320, id))-cost)
	r.Set(Key(4320, id*10000+skill), lv+1)
	return nil
}
func (e *Engine) AstrologyEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, row := range e.Config.Tables["Astrology"] {
		id := row.N("tid")
		if Get(r, Key(1320, id)) == 0 {
			continue
		}
		for _, v := range row.A("skills") {
			sid := gameconfig.Number(v)
			cfg := e.Config.Get("AstrologySkill", sid)
			lv := Get(r, Key(4320, id*10000+sid))
			if lv <= 0 || cfg.B("is_in") {
				continue
			}
			for _, x := range cfg.A("skills") {
				sk := e.Config.Get("Skill", gameconfig.Number(x))
				value, err := e.SkillValue(sk.N("tid"), lv)
				if err != nil {
					return err
				}
				for _, g := range row.A("giant") {
					if err = apply(sk.N("effect"), gameconfig.Number(g), value); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
func (e *Engine) AstrologyPower(r *storage.Role) (int64, error) {
	total := int64(0)
	for _, row := range e.Config.Tables["Astrology"] {
		id := row.N("tid")
		if Get(r, Key(1320, id)) == 0 {
			continue
		}
		power := row.N("add_power")
		for _, v := range row.A("skills") {
			sid := gameconfig.Number(v)
			lv := Get(r, Key(4320, id*10000+sid))
			if lv > 0 {
				n, err := e.CurveValue(e.Config.Get("AstrologySkill", sid).N("add_power"), lv)
				if err != nil {
					return 0, err
				}
				power += n
			}
		}
		r.Set(Key(15320, id), power)
		total += power
	}
	return total, nil
}

// Original source565 uses group size (including locked members) as divisor and
// excludes equipment/source14 and every source565 from the inherited baseline.
func (e *Engine) astrologyInherit(r *storage.Role, giant int64) (int64, int64, error) {
	atk, hp := int64(0), int64(0)
	for _, row := range e.Config.Tables["Astrology"] {
		id := row.N("tid")
		if Get(r, Key(1320, id)) == 0 {
			continue
		}
		members := row.A("giant")
		has := false
		for _, g := range members {
			has = has || gameconfig.Number(g) == giant
		}
		if !has || len(members) == 0 {
			continue
		}
		rate := int64(0)
		for _, v := range row.A("skills") {
			sid := gameconfig.Number(v)
			cfg := e.Config.Get("AstrologySkill", sid)
			lv := Get(r, Key(4320, id*10000+sid))
			if lv <= 0 || !cfg.B("is_in") {
				continue
			}
			for _, x := range cfg.A("skills") {
				sk := e.Config.Get("Skill", gameconfig.Number(x))
				if e.Config.Get("Effect", sk.N("effect")).N("prop") != 132 {
					return 0, 0, Deny("unverified astrology inheritance effect")
				}
				n, err := e.SkillValue(sk.N("tid"), lv)
				if err != nil {
					return 0, 0, err
				}
				rate += n
			}
		}
		if rate <= 0 {
			continue
		}
		a, h := int64(0), int64(0)
		for _, g := range members {
			tid := gameconfig.Number(g)
			if Get(r, Key(1022, tid)) == 0 {
				continue
			}
			base, err := e.combatGiantDepthMode(r, tid, 1, 0, false)
			if err != nil {
				return 0, 0, err
			}
			a += base.Attack
			h += base.HP
		}
		den := e.Config.Constants.N("ASTROLOGY_RESONANCE_RATE_DENOMINATOR") * int64(len(members))
		if den <= 0 {
			return 0, 0, Deny("invalid astrology inheritance denominator")
		}
		atk += int64(math.Ceil(float64(a) * float64(rate) / float64(den)))
		hp += int64(math.Ceil(float64(h) * float64(rate) / float64(den)))
	}
	return atk, hp, nil
}
