package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) climbRewardRows(kind int64) []gameconfig.Row {
	rows := []gameconfig.Row{}
	for _, row := range e.Config.Tables["ClimbReward"] {
		if row.N("type") == kind {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].N("rank") < rows[j].N("rank") })
	return rows
}

func (e *Engine) ClimbAchievement(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("ClimbReward", id)
	if Get(r, Key(2004, 114)) == 0 || row == nil || row.N("type") != 3 || Get(r, 3036) == 0 || Get(r, 3036) > row.N("rank") {
		return nil, Deny("climb achievement not reached")
	}
	if Get(r, Key(2036, id)) != 0 {
		return nil, Deny("climb achievement already claimed")
	}
	a := NewAward()
	if err := e.grantLists(r, a, row.A("reward"), row.A("reward_count")); err != nil {
		return nil, err
	}
	r.Set(Key(2036, id), true)
	return a, nil
}

func (e *Engine) ClimbRewardList(r *storage.Role, kind int64) (any, error) {
	if Get(r, Key(2004, 114)) == 0 || kind < 0 || kind > 1 {
		return nil, Deny("invalid climb reward scope")
	}
	list := []any{}
	start := int64(1)
	for _, row := range e.climbRewardRows(kind + 1) {
		a := NewAward()
		for i, id := range row.A("reward") {
			a.IDs = append(a.IDs, Key(13005, gameconfig.Number(id)))
			a.Counts = append(a.Counts, gameconfig.Number(row.A("reward_count")[i]))
		}
		list = append(list, map[string]any{"startRank": start, "endRank": row.N("rank"), "awardData": a})
		start = row.N("rank") + 1
	}
	return map[string]any{"rewardList": list}, nil
}

// Local ladder rewards settle once on the next successful role transaction.
// No reward is manufactured for skipped inactive periods.
func (e *Engine) ClimbDaily(r *storage.Role) error {
	if Get(r, Key(2004, 114)) == 0 {
		return nil
	}
	day := (e.Sec() + 28800) / 86400
	for _, p := range []struct {
		name                             string
		period, kind, timeAttr, rankAttr int64
	}{
		{"day", day, 1, 4036, 5036}, {"week", (day + 3) / 7, 2, 6036, 7036},
	} {
		key := "climb:settle:" + p.name
		old, exists := state(r)[key]
		if exists && old >= p.period {
			continue
		}
		if exists && state(r)["climb:participated:"+p.name] != 0 && Get(r, 1036) > 0 {
			for _, row := range e.climbRewardRows(p.kind) {
				if Get(r, 1036) <= row.N("rank") {
					if err := e.grantLists(r, NewAward(), row.A("reward"), row.A("reward_count")); err != nil {
						return err
					}
					r.Set(p.timeAttr, e.Sec())
					r.Set(p.rankAttr, Get(r, 1036))
					break
				}
			}
		}
		state(r)[key] = p.period
		state(r)["climb:participated:"+p.name] = 0
	}
	return nil
}

func (e *Engine) ClimbReports(r *storage.Role) ([]map[string]any, error) {
	if Get(r, Key(2004, 114)) == 0 {
		return nil, Deny("climb locked")
	}
	rows, err := readPrivate[[]map[string]any](r, "climb:records")
	if rows == nil {
		rows = []map[string]any{}
	}
	for _, row := range rows {
		if result, ok := climbReplayResult(r, row); ok {
			row["reportId"] = result.ReportID
			row["result"] = result
		}
	}
	return rows, err
}
