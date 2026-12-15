package gameplay

import "shiguang/pkg/storage"

func (e *Engine) SixCampFirstSync(actor *storage.Role) (bool, error) {
	start, _, _ := e.activityPeriod()
	st, err := readPrivate[*SixCampMilitaryState](actor, "six-camp:military")
	if err != nil {
		return false, err
	}
	if st == nil || st.Period != start {
		return true, nil
	}
	for _, kind := range e.Config.Tables["SoldierType"] {
		if Get(actor, Key(20147, kind.N("tid"))) > 0 {
			return false, nil
		}
	}
	return true, nil
}
