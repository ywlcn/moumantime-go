package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"time"
)

// Client MWar and city shield use login/server timezone (+8), weekdays 1..7.
// Existing battle settlement remains valid after midnight; only new deployment is gated.
func (e *Engine) warCenterBattleDayCheck(r *storage.Role, city int64) error {
	row := e.Config.Get("WarMap", Get(r, 71041))
	if row == nil {
		return Deny("war center configuration missing")
	}
	if row.N("center_city") != city {
		return nil
	}
	configured, ok := e.Config.Constants["WAR_CENTER_FIGHT_DAY"].(string)
	if !ok {
		return Deny("center battle schedule missing")
	}
	variants := strings.Split(configured, ",")
	index := Get(r, 84041)
	if index < 0 || index >= int64(len(variants)) {
		return Deny("invalid center battle schedule index")
	}
	if variants[index] == "" {
		return nil
	}
	weekday := int(time.Unix(e.Sec(), 0).In(time.FixedZone("server", 8*3600)).Weekday())
	if weekday == 0 {
		weekday = 7
	}
	allowed := false
	for _, entry := range strings.Split(variants[index], "|") {
		n, err := strconv.Atoi(entry)
		if err != nil || n < 1 || n > 7 {
			return Deny("invalid center battle weekday")
		}
		if n == weekday {
			allowed = true
		}
	}
	if !allowed {
		return Deny("center city battle unavailable today")
	}
	return nil
}
