package gameplay

import "shiguang/pkg/storage"

type budoTaskProgress struct{ Period, Day, DailyBattles, Score int64 }

const budoTaskKey = "budo:task-progress:v1"

// Called only after successful world-owned BudoLocal operations in the same
// transaction. Replayed requests are handled by the existing route receipt.
func (e *Engine) budoTaskProject(r *storage.Role, player *BudoLocalPlayer, battle bool) error {
	p, err := readPrivate[budoTaskProgress](r, budoTaskKey)
	if err != nil {
		return err
	}
	period, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	if p.Period != period {
		p = budoTaskProgress{Period: period, Day: day}
	}
	if p.Day != day {
		p.Day = day
		p.DailyBattles = 0
	}
	if battle {
		p.DailyBattles++
	}
	p.Score = player.Score
	return writePrivate(r, budoTaskKey, p)
}
func (e *Engine) budoTaskValue(r *storage.Role, source string, period int64) (int64, error) {
	p, err := readPrivate[budoTaskProgress](r, budoTaskKey)
	if err != nil {
		return 0, err
	}
	if p.Period != period {
		return 0, nil
	}
	if source == "budo_score" {
		return p.Score, nil
	}
	if p.Day != (e.Sec()+28800)/86400 {
		return 0, nil
	}
	return p.DailyBattles, nil
}
