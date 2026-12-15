package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) RankingActivityPeriod() int64 { start, _, _ := e.activityPeriod(); return start }

func (e *Engine) NumericRankFactSpec(tid int64) (storage.RankFactDefinition, int64, error) {
	row := e.Config.Get("Rank", tid)
	if row == nil || row.N("item") != 0 || row.B("act_rank") || (row.N("attr") == 0 && tid != 1701) {
		return storage.RankFactDefinition{}, 0, Deny("rank scope unavailable")
	}
	period := int64(0)
	if tid == 115 {
		period = (e.Sec() + 28800) / 86400
	}
	if tid == 1701 {
		period, _, _ = e.horseActivityWeek()
	}
	return storage.RankFactDefinition{ID: tid, Attribute: row.N("attr"), InitialAttribute: row.N("init_attr"), Minimum: row.N("min_value"), Ascending: tid == 108}, period, nil
}

// Ranking read contracts stay beside their consumers. These are committed
// projections, not cached reward eligibility or partial writable roles.
func (e *Engine) RoleRankingProjection(tid int64) storage.RankingProjection {
	p := storage.RankingProjection{}
	if row := e.Config.Get("Rank", tid); row != nil {
		for _, key := range []string{"attr", "init_attr"} {
			if id := row.N(key); id != 0 {
				p.Attributes = append(p.Attributes, fmt.Sprint(id))
			}
		}
	}
	if tid == 107 || tid == 109 {
		p.Attributes = append(p.Attributes, "2077", "3077")
		p.State = []string{"monster:previous-day", "monster:previous-damage"}
	}
	if tid == 115 {
		p.State = append(p.State, "union-boss:day")
	}
	if tid == 1701 {
		p.State = append(p.State, "horse:activity-week", "horse:activity-score")
	}
	return p
}
func (e *Engine) AgeRankingProjection() storage.RankingProjection {
	p := storage.RankingProjection{Attributes: []string{"1061"}}
	for _, row := range e.Config.Tables["Age"] {
		if !row.B("ignore_rank") {
			id := row.N("tid")
			p.Attributes = append(p.Attributes, fmt.Sprint(Key(6007, id)), fmt.Sprint(Key(2007, id)))
		}
	}
	return p
}
func (e *Engine) ActivityRankingProjection(id int64) storage.RankingProjection {
	p := storage.RankingProjection{Attributes: []string{"1061", "7001"}, Data: []string{fmt.Sprintf("activity:%d", id)}}
	switch id {
	case FeastActivityID:
		for _, banquet := range e.Config.Tables["FeastOpen"] {
			p.Attributes = append(p.Attributes, fmt.Sprint(Key(12316, banquet.N("tid"))))
		}
	case SonOfGodsActivityID:
		p.Data = append(p.Data, "son-of-gods:v1")
	case RocketActivityID:
		p.Attributes = append(p.Attributes, fmt.Sprint(Key(2004, 8034)))
		p.Data = append(p.Data, "rocket-qualification:v1", "rocket-explore-rank:v1")
	case JoyLifeActivityID:
		p.Attributes = append(p.Attributes, fmt.Sprint(Key(2004, 5150)))
		p.Data = append(p.Data, joyLifeStateKey)
	}
	return p
}

func (e *Engine) RankSummaryProjection() storage.RankingProjection {
	p := storage.RankingProjection{Attributes: []string{"1061"}}
	for _, d := range genericActivityDefinitions() {
		if d.Publish && d.Rank > 0 {
			p.Data = append(p.Data, fmt.Sprintf("activity:%d", d.ID))
		}
	}
	return p
}
func (e *Engine) SageRankingProjection() storage.RankingProjection {
	p := storage.RankingProjection{Attributes: []string{"1061", "62099"}, Data: []string{"sage:titles"}}
	for _, row := range e.Config.Tables["LeaderTitle"] {
		if row.N("sage_record") != 0 {
			p.Attributes = append(p.Attributes, fmt.Sprint(Key(12003, row.N("tid"))))
		}
	}
	return p
}
