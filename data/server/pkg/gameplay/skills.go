package gameplay

import "shiguang/pkg/gameconfig"

// SkillValue follows client propBase.getSkillValue, including ComLv-backed skills.
func (e *Engine) SkillValue(id, level int64) (int64, error) {
	if level <= 0 {
		return 0, nil
	}
	s := e.Config.Get("Skill", id)
	if s == nil {
		return 0, Deny("unknown skill")
	}
	if s.N("upgrade_type") != 0 {
		return e.CurveValue(s.N("upgrade_type"), level)
	}
	v := s.A("value")
	if len(v) < 2 {
		return 0, Deny("missing skill values")
	}
	base, step := gameconfig.Number(v[0]), gameconfig.Number(v[1])
	if level > 1000000 || step > 9000000000 || step < -9000000000 {
		return 0, Deny("skill value overflow")
	}
	return base + step*(level-1), nil
}
func (e *Engine) levelByTotal(curve, total int64) int64 {
	row := e.Config.Get("ComLv", curve)
	if row.N("type") != 3 {
		return 0
	}
	xs, ys := row.A("arg1s"), row.A("arg2s")
	var level int64
	for i, y := range ys {
		if i < len(xs) && gameconfig.Number(y) <= total {
			level = gameconfig.Number(xs[i])
		}
	}
	return level
}
