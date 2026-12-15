package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Display acknowledgements never write normal 812 attributes or authorize cost.
func (e *Engine) SixCampPeakDisplayAck(actor *storage.Role, id, value int64) error {
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return err
	}
	if m.Union <= 0 || m.Camp < 101 || m.Camp > 112 {
		return Deny("peak entry required for display acknowledgement")
	}
	switch id {
	case 76147:
		if value != 1 {
			return Deny("invalid peak task completion acknowledgement")
		}
		// The native task list selects param[1]==1 across the exact detail config.
		// Until personal tasks have authoritative producers, never acknowledge one.
		detail, err := e.SixCampPeakDetail(actor)
		if err != nil {
			return err
		}
		conditions := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["conditionConfig"].([]any)
		for _, entry := range conditions {
			row := gameconfig.Row(entry.(map[string]any))
			params := row.A("param")
			if strings, ok := row["param"].([]string); ok {
				for _, value := range strings {
					params = append(params, value)
				}
			}
			if len(params) > 1 && gameconfig.Number(params[1]) == 1 {
				return Deny("peak personal tasks require completion")
			}
		}
		m.TaskAllFinished = true
	case 11147:
		v, err := e.sixCampPeakSpeedDeposit(actor)
		if err != nil {
			return err
		}
		choices := e.Config.Constants.A("SIX_CAMP_AUTO_SPEEDUP_CHOOSE")
		if value < 0 || value >= int64(len(choices)) {
			return Deny("invalid peak speed choice")
		}
		v.Index = value
		v.Threshold = gameconfig.Number(choices[value])
		return writePrivate(actor, "six-camp-peak:auto-speed", v)

	case Key(63147, 815):
		if value < 0 || value > 1 || e.Sec() < m.Period+26*3600 || e.Sec() >= m.Period+144*3600 {
			return Deny("invalid peak task guide acknowledgement")
		}
		m.TaskGuideShown = m.TaskGuideShown || value == 1
	case int64(2147):
		if m.SyncCD == 0 || value < 0 || value > m.SyncCD {
			return Deny("invalid peak cooldown acknowledgement")
		}
	case Key(13147, m.Period*1000):
		if value < 0 || value > m.SpeedUsed {
			return Deny("invalid peak manual speed count")
		}
		m.SpeedShown = m.SpeedUsed
	default:
		return Deny("unsupported peak display key")
	}
	return writePrivate(actor, "six-camp-peak:military", m)
}
