package gameplay

func (e *Engine) WarUnionQualification(g *UnionData) error {
	if g == nil {
		return Deny("actual union membership required")
	}
	level, members := e.Config.Constants.N("WAR_UNION_LV"), e.Config.Constants.N("WAR_UNION_MEM")
	if level <= 0 || members <= 0 {
		return Deny("war union eligibility configuration missing")
	}
	if g.Level < level || int64(len(g.Members)) < members {
		return Deny("union does not meet world expedition level/member requirements")
	}
	return nil
}
