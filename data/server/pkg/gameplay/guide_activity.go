package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// requireActivityGuide translates only verified UI-local guide prerequisites.
// Voyage sets act_new_begin_guide locally after enter; ActivityHub sets hub_focus
// locally when selecting a tab. Neither value is a server-persisted entitlement.
// Guide completion may use the corresponding accessible activity instead, while
// ordinary conditions and reward eligibility continue through Require unchanged.
func (e *Engine) requireActivityGuide(r *storage.Role, guideID, kind int64, args []any) (bool, error) {
	var activityID, activityType int64
	switch {
	case guideID == 5153 && kind == 214 && len(args) == 0:
		activityID, activityType = VoyageBuildActivityID, 160
	case (guideID == 7271 || guideID == 7272) && kind == 1070 && len(args) == 1 && gameconfig.Number(args[0]) == 188:
		activityID, activityType = JigsawPuzzleActivityID, 279
	default:
		return false, nil
	}
	d, err := e.genericDefinition(r, activityID)
	if err != nil {
		return true, err
	}
	start, _, showEnd := e.activityPeriod()
	if !d.Publish || d.Type != activityType || e.Sec() < start || e.Sec() >= showEnd {
		return true, Deny("guide activity unavailable")
	}
	return true, nil
}
