package gameplay

import "fmt"

// These definitions expose inactive intelligence without claiming a combat
// effect. City-event activation is not part of the current state machine.
type sixCampBuffDefinition struct {
	ID                int64
	Name, Desc        string
	EffectID, Percent int64
}

func sixCampBuffConfigs() []any {
	rows := []any{}
	for _, b := range specialActivities.SixCampBuffs {
		if b.ID <= 0 || b.Name == "" || b.Desc == "" || b.EffectID != 0 || b.Percent != 0 {
			panic("invalid inactive six camp buff catalog")
		}
		rows = append(rows, map[string]any{"id": b.ID, "buffId": b.ID, "name": b.Name, "desc": b.Desc, "buffEffect": fmt.Sprintf("%d|%d", b.EffectID, b.Percent)})
	}
	return rows
}

func sixCampInactiveBuffParameters(params map[string]string) {
	// Native values are hours, not seconds; the range is an explicit ID list.
	windows := ""
	for i, w := range specialActivities.SixCampBuffWindows {
		if w[0] < 0 || w[0] > w[1] || w[1] >= w[2] || w[2] > 24 {
			panic("invalid six camp buff hours")
		}
		if i > 0 {
			windows += ";"
		}
		windows += fmt.Sprintf("%d|%d|%d", w[0], w[1], w[2])
	}
	params["SIX_CAMP_CITY_EVENT_TIME"] = windows
	ids := ""
	for i, b := range specialActivities.SixCampBuffs {
		if i > 0 {
			ids += "|"
		}
		ids += fmt.Sprint(b.ID)
	}
	params["SIX_CAMP_REFRESH_BUFF_RANGE"] = ids
}

func sixCampPeakScheduleConfigs() []any {
	rows := []any{}
	score := ""
	for i := 1; i <= 12; i++ {
		if i > 1 {
			score += "|"
		}
		score += fmt.Sprintf("%d;0", i)
	}
	// Peak uses one real map and territorial standings. The shared native
	// three-floor widget requires all floor rows, but no promotion points or
	// floor reward may be invented for its absent promotion mechanism.
	for _, floor := range []int64{10000, 10001, 10002} {
		rows = append(rows, map[string]any{"rankId": floor, "up": int64(0), "score": score, "reward": ""})
	}
	return rows
}
