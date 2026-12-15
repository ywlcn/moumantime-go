package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Facilities are permanent unlocks, gated by assigned workers, not factory level.
func (e *Engine) UnlockFacility(r *storage.Role, id int64) error {
	f := e.Config.Get("Facility", id)
	if f == nil {
		return Deny("unknown facility")
	}
	if Get(r, Key(29020, id)) > 0 {
		return Deny("facility already unlocked")
	}
	if Get(r, Key(3020, f.N("build"))) == 0 {
		return Deny("building locked")
	}
	if pre := f.N("pre_facility"); pre > 0 && Get(r, Key(29020, pre)) == 0 {
		return Deny("previous facility required")
	}
	factory := e.Factory(f.N("build"))
	if factory == nil || factory.N("work_count") <= 0 {
		return Deny("invalid facility factory")
	}
	if Get(r, Key(4020, f.N("build"))) < f.N("need_factory_lv")*factory.N("work_count") {
		return Deny("not enough assigned workers")
	}
	r.Set(Key(29020, id), 1)
	return nil
}

func (e *Engine) facilityEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	return e.cachedEffects(r, "fx:facility", e.collectFacilityEffects, apply)
}

func (e *Engine) collectFacilityEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	for _, f := range e.Config.Tables["Facility"] {
		if Get(r, Key(29020, f.N("tid"))) == 0 {
			continue
		}
		for _, raw := range f.A("unlock_skills") {
			s := e.Config.Get("Skill", gameconfig.Number(raw))
			if s == nil {
				return Deny("unknown facility skill")
			}
			v, err := e.SkillValue(s.N("tid"), 1)
			if err != nil {
				return err
			}
			if err = apply(s.N("effect"), s.N("effect_arg"), v); err != nil {
				return err
			}
		}
	}
	return nil
}
