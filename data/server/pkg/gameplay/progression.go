package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

func state(r *storage.Role) map[string]int64 {
	if r.State == nil {
		r.State = map[string]int64{}
	}
	return r.State
}
func (e *Engine) Guide(r *storage.Role, id int64) error {
	g := e.Config.Get("Guide", id)
	if g == nil {
		return Deny("unknown guide")
	}
	if Get(r, Key(11010, id)) > 0 {
		return nil
	}
	for _, con := range g.A("unlock_con") {
		// Unlocking is historical: finishing a guide may itself move the event past
		// the state that originally unlocked it (e.g. move-in guide 1027: 2 -> 4).
		kind, args := Args(con)
		if handled, err := e.requireActivityGuide(r, id, kind, args); handled {
			if err != nil {
				return err
			}
			continue
		}
		if kind == 149 && len(args) > 0 && Get(r, Key(5011, gameconfig.Number(args[0]))) == 4 {
			continue
		}
		if (kind == 148 || kind == 151) && len(args) > 0 {
			minimum := int64(2)
			if kind == 151 {
				minimum = 3
			}
			if Get(r, Key(6010, gameconfig.Number(args[0]))) >= minimum {
				continue
			}
		}
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	r.Set(Key(11010, id), 1)
	return nil
}
func (e *Engine) Trigger(r *storage.Role, id int64) error {
	n := e.Config.Get("EventTriggerNode", id)
	if n == nil {
		return Deny("unknown trigger")
	}
	if Get(r, Key(14010, id)) > 0 {
		return nil
	}
	if err := e.Require(r, n["con"], 0); err != nil {
		return err
	}
	skip, err := e.Check(r, n["skip_con"], 0)
	if err != nil {
		return err
	}
	if skip {
		return Deny("event no longer available")
	}
	ev := n.N("event")
	row := e.Config.Get("MapEvent", ev)
	if row == nil || row.N("type") != 1 && e.Config.Get("ChooseEvent", ev) == nil && (row.N("type") != 3 || e.Config.Get("AppointEvent", ev) == nil) {
		return Deny("event type not implemented")
	}
	r.Set(Key(14010, id), 1)
	if Get(r, Key(6010, ev)) == 0 {
		r.Set(Key(6010, ev), 1)
		// IceGuide's BUILD_UNLOCK(301) listener starts the move-in event immediately.
		if ev == 14 && Get(r, Key(3020, 301)) > 0 {
			r.Set(Key(6010, ev), 2)
		}
		if p := row.A("posList"); len(p) > 0 {
			r.Set(Key(21010, ev), gameconfig.Number(p[0]))
		}
	}
	return nil
}
func (e *Engine) MapState(r *storage.Role, id, next int64) error {
	row := e.Config.Get("MapEvent", id)
	// Original MMapEvent._fixErrorEvent retires these eight tutorial events
	// on login from age 3 onward. Awards still use MapAward's durable flag.
	if row != nil && id >= 99 && id <= 106 && next == 4 && Get(r, 1007) >= 3 {
		r.Set(Key(6010, id), 4)
		return nil
	}
	if row != nil && row.N("type") == 3 && e.Config.Get("AppointEvent", id) != nil {
		e.SettleMapAppoints(r)
		if next > 0 && next == Get(r, Key(6010, id)) {
			return nil
		}
		return Deny("appointment state requires start or commit")
	}
	choice := e.Config.Get("ChooseEvent", id) != nil
	if row == nil || row.N("type") != 1 && !choice {
		return Deny("unsupported map event")
	}
	old := Get(r, Key(6010, id))
	if old == 0 && next >= 1 && next <= 4 {
		if err := e.InitializeGuideEvent(r, id); err != nil {
			return err
		}
		old = Get(r, Key(6010, id))
	}
	if old == next {
		return nil
	}
	if choice && next >= 3 {
		return Deny("event choice requires commit")
	}
	// Client settings are coalesced per frame, so intermediate visual states may be omitted.
	// Trigger ownership and the configured finish condition still gate completion.
	if old < 1 || next <= old || next > 4 {
		return Deny("invalid map event transition")
	}
	if next >= 3 {
		if err := e.Require(r, row["finish_con"], 0); err != nil {
			return err
		}
	}
	r.Set(Key(6010, id), next)
	return nil
}

// The exact cfg556 GuideStep functions create these events on the client.
func (e *Engine) InitializeGuideEvent(r *storage.Role, id int64) error {
	steps := map[int64]int64{24: 100801, 26: 101301, 30: 200401, 31: 203401, 32: 400101, 27: 102001, 29: 203601, 101: 202101, 102: 202101, 100: 202401}
	if id == 32 && Get(r, Key(2004, 2024)) == 0 {
		return Deny("time gate prerequisite locked")
	}
	step, ok := steps[id]
	if !ok {
		return Deny("event requires server trigger")
	}
	for _, guide := range e.Config.Tables["Guide"] {
		for _, raw := range guide.A("sub_list") {
			if gameconfig.Number(raw) != step {
				continue
			}
			valid := true
			if Get(r, Key(11010, guide.N("tid"))) == 0 {
				for _, con := range guide.A("unlock_con") {
					passed, err := e.Check(r, con, 0)
					if err != nil || !passed {
						valid = false
						break
					}
				}
			}
			if valid {
				r.Set(Key(6010, id), 1)
				return nil
			}
		}
	}
	return Deny("guide event locked")
}

func (e *Engine) MapPosition(r *storage.Role, id, pos int64) error {
	row := e.Config.Get("MapEvent", id)
	if row == nil {
		return Deny("unknown event")
	}
	valid := false
	for _, p := range row.A("posList") {
		if gameconfig.Number(p) == pos {
			valid = true
		}
	}
	if !valid {
		return Deny("invalid event position")
	}
	if Get(r, Key(6010, id)) == 0 {
		if err := e.InitializeGuideEvent(r, id); err != nil {
			return err
		}
	}
	r.Set(Key(21010, id), pos)
	return nil
}
func (e *Engine) MapAward(r *storage.Role, id int64) (*Award, error) {
	a := NewAward()
	row := e.Config.Get("MapEvent", id)
	if row == nil || row.N("type") != 1 || Get(r, Key(6010, id)) < 1 {
		return nil, Deny("event unfinished")
	}
	if Get(r, Key(23010, id)) > 0 {
		return a, nil
	}
	if err := e.Require(r, row["finish_con"], 0); err != nil {
		return nil, err
	}
	r.Set(Key(6010, id), 4)
	items, counts := row.A("award_item"), row.A("award_count")
	if len(items) != len(counts) {
		return nil, Deny("invalid event reward")
	}
	for i, item := range items {
		if err := e.Grant(r, a, gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
	}
	r.Set(Key(23010, id), 1)
	return a, nil
}
func (e *Engine) Research(r *storage.Role, id int64) error {
	t := e.Config.Get("Tech", id)
	if t == nil {
		return Deny("unknown technology")
	}
	if Get(r, Key(1012, id)) > 0 || Get(r, 3012) == id {
		return nil
	}
	if Get(r, 3012) != 0 {
		return Deny("research already active")
	}
	if t.N("age") > Get(r, 1007) {
		return Deny("technology age locked")
	}
	for _, p := range t.A("prev") {
		if Get(r, Key(1012, gameconfig.Number(p))) == 0 {
			return Deny("previous technology required")
		}
	}
	if err := e.Require(r, t["unlock_con"], 0); err != nil {
		return err
	}
	items, counts := t.A("cost_item"), t.A("cost_count")
	if len(items) != len(counts) {
		return Deny("invalid research costs")
	}
	for i, item := range items {
		if err := Spend(r, gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
			return err
		}
	}
	e.SyncTechExchange(r)
	r.Set(3012, id)
	clearResearchAid(r, 10012, 12012)
	r.Set(24051, false)
	r.Set(4012, e.Sec())
	seconds, err := e.researchSeconds(r, t.N("dev_time"), 13)
	if err != nil {
		return err
	}
	r.Set(5012, e.Sec()+seconds)
	return nil
}
func (e *Engine) FinishResearch(r *storage.Role) error {
	id := Get(r, 3012)
	if id == 0 {
		return nil
	}
	if e.Sec() < Get(r, 5012) {
		return Deny("research not finished")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(1012, id), 1)
	state(r)["tech:study_seconds"] += e.Config.Get("Tech", id).N("dev_time")
	r.Set(14012, state(r)["tech:study_seconds"]/60)
	r.Set(2012, Get(r, 2012)+1)
	e.SyncTechExchange(r)
	r.Set(3012, 0)
	r.Set(4012, 0)
	r.Set(5012, 0)
	clearResearchAid(r, 10012, 12012)
	r.Set(24051, false)
	return nil
}
func (e *Engine) LeaderLevelUp(r *storage.Role) error {
	level := Get(r, 5001)
	current, next := e.Config.Get("Leader", level), e.Config.Get("Leader", level+1)
	if current == nil || next == nil || current.N("leader_age") != next.N("leader_age") {
		return Deny("leader age advancement required")
	}
	if Get(r, Key(13005, 100000)) < current.N("need_people") || Get(r, Key(13005, 100021)) < current.N("need_land") {
		return Deny("leader requirements not satisfied")
	}
	if err := e.LevelRewards(r, next); err != nil {
		return err
	}
	r.Set(5001, level+1)
	r.Set(18001, e.Sec())
	return nil
}
func (e *Engine) BuildLevel(id, lv int64) gameconfig.Row {
	return e.Config.BuildLevel(id, lv)
}
func (e *Engine) UnlockBuild(r *storage.Role, id int64) error {
	b := e.Config.Get("Build", id)
	if b == nil {
		return Deny("unknown building")
	}
	if Get(r, Key(3020, id)) > 0 {
		return nil
	}
	// Types 1/5/6/7 are collection / gathering UI entrances. Types 8/11/12/15
	// are city facilities (含民意告示牌 type11) that only need unlock_con + cost.
	simpleEntrance := (b.N("type") == 1 || b.N("type") == 5 || b.N("type") == 6 || b.N("type") == 7) && b.N("build_cost_item") == 0 && b.N("build_cost_count") == 0 && len(b.A("unlock_skills")) == 0
	switch b.N("type") {
	case 2, 3, 4, 8, 11, 12, 13, 15, 999:
	default:
		if !simpleEntrance {
			return Deny(fmt.Sprintf("building %d type %d not implemented", id, b.N("type")))
		}
	}
	if b.N("map") > 0 && Get(r, Key(14020, b.N("map"))) == 0 {
		return Deny("building map locked")
	}
	if err := e.Require(r, b["unlock_con"], 0); err != nil {
		return err
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if err := Spend(r, b.N("build_cost_item"), b.N("build_cost_count")); err != nil {
		return err
	}
	r.Set(Key(3020, id), 1)
	r.Set(Key(2020, id), 1)
	return nil
}
func (e *Engine) LevelBuild(r *storage.Role, id int64) error {
	b := e.Config.Get("Build", id)
	if b == nil || (b.N("type") != 2 && b.N("type") != 3 && b.N("type") != 4 && b.N("type") != 13) || Get(r, Key(3020, id)) == 0 {
		return Deny("building locked or unsupported")
	}
	level := Get(r, Key(2020, id))
	if Get(r, 5001) < level+1 {
		return Deny("leader level required")
	}
	row := e.BuildLevel(id, level)
	next := e.BuildLevel(id, level+1)
	if row == nil || next == nil {
		return Deny("building level limit")
	}
	if b.N("type") == 2 && Get(r, Key(27020, e.Factory(id).N("tid"))) < row.N("factory_lv_limit") {
		return Deny("factory upgrade required")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if row.N("lvUp_build") > 0 && Get(r, Key(2020, row.N("lvUp_build"))) < row.N("lvUp_build_lv") {
		return Deny("required building level missing")
	}
	items, costs := b.A("lv_cost"), row.A("cost")
	if len(items) != len(costs) {
		return Deny("invalid upgrade costs")
	}
	for i, item := range items {
		count := gameconfig.Number(costs[i])
		if e.ResRushDiscount(r, id) {
			var err error
			count, err = e.ResRushUpgradeCost(r, id, gameconfig.Number(item), count)
			if err != nil {
				return err
			}
		}
		if err := Spend(r, gameconfig.Number(item), count); err != nil {
			return err
		}
	}
	r.Set(Key(2020, id), level+1)
	return nil
}
func (e *Engine) Collect(r *storage.Role, ids, counts []int64) (*Award, error) {
	if len(ids) == 0 || len(ids) != len(counts) || len(ids) > 8 {
		return nil, Deny("invalid collection batch")
	}
	a := NewAward()
	seen := map[int64]bool{}
	for i, id := range ids {
		if seen[id] {
			return nil, Deny("duplicate collection building")
		}
		seen[id] = true
		build := e.Config.Get("Build", id)
		if build == nil || build.N("type") != 1 || build.N("res_tid") == 0 || Get(r, Key(3020, id)) == 0 || counts[i] < 1 || counts[i] > 50 {
			return nil, Deny("invalid collection")
		}
		if err := e.Require(r, build["unlock_con"], 0); err != nil {
			return nil, err
		}
		key := "collect:" + strconv.FormatInt(id, 10)
		now := e.Sec() * 1000
		last := state(r)[key]
		interval := e.Config.Constants.N("COLLECT_CLICK_MS")
		if interval < 1 {
			return nil, Deny("invalid collect interval")
		}
		if last < now-5000 {
			last = now - 5000
		}
		end := last + counts[i]*interval
		if end > now {
			return nil, Deny("collection too fast")
		}
		gain := e.Config.Get("Leader", Get(r, 5001)).N("collect_rate")
		if gain < 1 {
			return nil, Deny("collection value unavailable")
		}
		item := build.N("res_tid")
		if err := e.Grant(r, a, item, gain*counts[i]); err != nil {
			return nil, err
		}
		state(r)[key] = end
	}
	return a, nil
}
func (e *Engine) Summon(r *storage.Role, count int64) error {
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	if Get(r, 4002) != 0 && Get(r, Key(2004, 142)) != 0 {
		return Deny("automatic recruitment is enabled")
	}
	if count < 1 || count > 100 || Get(r, Key(13005, 100000))+count > Get(r, 5002) {
		return Deny("population capacity exceeded")
	}
	gain := count
	if e.PeopleAddRemaining(r) > 0 {
		gain = min(Get(r, 5002)-Get(r, Key(13005, 100000)), count*e.Config.Constants.N("PEOPLE_ADD_RATE")/1000)
	}
	curve := e.Config.Get("ComLv", e.Config.Constants.N("SUMMON_COST"))
	if curve == nil || curve.N("type") != 1 {
		return Deny("unsupported recruitment cost")
	}
	xs, ys := curve.A("arg1s"), curve.A("arg2s")
	if len(xs) != len(ys) {
		return Deny("invalid recruitment curve")
	}
	total := int64(0)
	for n := int64(1); n <= count; n++ {
		lv := Get(r, 22002) + n
		cost := int64(-1)
		for i, x := range xs {
			if gameconfig.Number(x) <= lv {
				cost = gameconfig.Number(ys[i])
			}
		}
		if cost < 0 {
			return Deny("missing recruitment cost")
		}
		total += cost
	}
	if err := Spend(r, 100002, total); err != nil {
		return err
	}
	if err := e.Grant(r, NewAward(), 100000, gain); err != nil {
		return err
	}
	r.Set(22002, Get(r, 22002)+count)
	return nil
}
func (e *Engine) Derived(r *storage.Role) error {
	leader := e.Config.Get("Leader", Get(r, 5001))
	if leader == nil {
		return fmt.Errorf("unknown persisted leader level")
	}
	r.Set(9020, leader.N("collect_rate"))
	r.Set(64001, leader.N("leader_age"))
	for _, person := range e.Config.Tables["PeopleAge"] {
		if person.N("age") != 1 || len(person.A("skills")) != 0 || Get(r, Key(1019, person.N("people"))) > 0 {
			continue
		}
		eligible := true
		for _, con := range person.A("need_con") {
			ok, err := e.Check(r, con, 0)
			if err != nil || !ok {
				eligible = false
				break
			}
		}
		if eligible {
			r.Set(Key(1019, person.N("people")), 1)
		}
	}
	capacity := int64(0)
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") != 3 || Get(r, Key(3020, b.N("tid"))) == 0 {
			continue
		}
		row := e.BuildLevel(b.N("tid"), Get(r, Key(2020, b.N("tid"))))
		if row == nil {
			return fmt.Errorf("missing building level")
		}
		effects, values := b.A("lv_effects"), row.A("lv_value")
		for i, eff := range effects {
			if gameconfig.Number(eff) == 3025 && i < len(values) {
				v := gameconfig.Number(values[i])
				capacity += v
				r.Set(Key(14099, b.N("tid")), v)
			}
		}
	}
	r.Set(5002, capacity)
	return e.ProductionDerived(r)
}
