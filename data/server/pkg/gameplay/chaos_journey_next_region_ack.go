package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Original showExploreAward sets only this global guide readiness flag. It
// mirrors checkGoToNextCityCon, not a request to spend jade or move regions.
func (e *Engine) ChaosJourneyNextRegionAck(r *storage.Role, id, value int64) error {
	if id != 18326 || value != 1 || Get(r, Key(2004, 8022)) == 0 {
		return Deny("invalid chaos next region acknowledgement")
	}

	start, end, _ := e.activityPeriod()
	p, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
	if err != nil {
		return err
	}
	if e.Sec() < start+86400 || e.Sec() >= end || p == nil || p.Period != start || !p.Entered || p.Region < 1 {
		return Deny("chaos next region guide unavailable")
	}
	if Get(r, id) == 1 {
		return nil
	}
	detail, err := e.ChaosJourneyDetail(r)
	if err != nil {
		return err
	}
	var cfg map[string][]gameconfig.Row
	if err = json.Unmarshal([]byte(detail.(map[string]any)["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &cfg); err != nil {
		return err
	}
	var next gameconfig.Row
	for _, row := range cfg["t_s_activity_chaos_region"] {
		if row.N("id") == p.Region+1 {
			next = row
			break
		}
	}
	if next == nil {
		return Deny("chaos next region missing")
	}
	costs := joyLifePairs(fmt.Sprint(next["consumeCondition"]), "|", "=")
	itemReady := len(costs) > 0 && costs[0][0] > 0 && costs[0][1] > 0 && Get(r, Key(13005, costs[0][0])) >= costs[0][1]
	if len(chaosJourneyNextRegions(p)) == 0 && !itemReady {
		return Deny("chaos next region requirement not met")
	}
	r.Set(id, true)
	return nil
}
