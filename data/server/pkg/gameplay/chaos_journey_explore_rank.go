package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const chaosExploreRankKey = "chaos-journey:explore-rank:v1"

type ChaosExploreRankRow struct {
	Player, Score int64
	Account       string
}
type ChaosExploreRankBook struct {
	Period int64
	Frozen bool
	Rows   map[int64]ChaosExploreRankRow
}

func (e *Engine) chaosProjectExploreRank(world, actor *storage.Role) error {
	p, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		return nil
	}
	s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return err
	}
	if s == nil || s.Period != p {
		return nil
	}
	if actor.ID <= 0 || actor.Account == "" || actor.Account == world.Account || s.Score < 0 || s.Score > 9007199254740991 {
		return fmt.Errorf("invalid chaos explorer")
	}
	b, err := readPrivate[*ChaosExploreRankBook](world, chaosExploreRankKey)
	if err != nil {
		return err
	}
	if b == nil || b.Period != p {
		b = &ChaosExploreRankBook{Period: p, Rows: map[int64]ChaosExploreRankRow{}}
	}
	if b.Frozen {
		return Deny("chaos exploration rank settled")
	}
	if b.Rows == nil {
		b.Rows = map[int64]ChaosExploreRankRow{}
	}
	old, ok := b.Rows[actor.ID]
	if ok && (old.Account != actor.Account || s.Score < old.Score) {
		return fmt.Errorf("chaos exploration index identity/score mismatch")
	}
	if !ok && len(b.Rows) >= 4096 {
		return Deny("chaos explorer limit reached")
	}
	b.Rows[actor.ID] = ChaosExploreRankRow{actor.ID, s.Score, actor.Account}
	return writePrivate(world, chaosExploreRankKey, b)
}
func (e *Engine) ChaosExploreWithHelp(world, actor *storage.Role, op string, activity, count, wonder, energy int64) (any, error) {
	v, err := e.chaosExploreWithHelp(world, actor, op, activity, count, wonder, energy)
	if err != nil {
		return nil, err
	}
	if err = e.chaosProjectExploreRank(world, actor); err != nil {
		return nil, err
	}
	return v, nil
}
func (e *Engine) ChaosHelp(world, actor, owner *storage.Role, op string, activity, action, created int64) (any, error) {
	_, end, _ := e.activityPeriod()
	if op != "helpList" && e.Sec() >= end {
		return nil, Deny("chaos help activity ended")
	}
	v, err := e.chaosHelp(world, actor, owner, op, activity, action, created)
	if err != nil {
		return nil, err
	}
	if err = e.chaosProjectExploreRank(world, actor); err != nil {
		return nil, err
	}
	return v, nil
}
func (e *Engine) ChaosExploreRank(world, actor *storage.Role, partition int64) (*ActivityRankListResult, error) {
	if partition != 0 || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos exploration rank unavailable")
	}
	if err := e.chaosProjectExploreRank(world, actor); err != nil {
		return nil, err
	}
	p, end, _ := e.activityPeriod()
	b, err := readPrivate[*ChaosExploreRankBook](world, chaosExploreRankKey)
	if err != nil {
		return nil, err
	}
	if b == nil || b.Period != p {
		b = &ChaosExploreRankBook{Period: p, Rows: map[int64]ChaosExploreRankRow{}}
	}
	if len(b.Rows) > 4096 {
		return nil, fmt.Errorf("invalid chaos explorer count")
	}
	rows := []ChaosExploreRankRow{}
	for id, r := range b.Rows {
		if id != r.Player || id <= 0 || r.Account == "" || r.Score < 0 || r.Score > 9007199254740991 {
			return nil, fmt.Errorf("invalid chaos exploration row")
		}
		if r.Score > 0 {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score == rows[j].Score {
			return rows[i].Player < rows[j].Player
		}
		return rows[i].Score > rows[j].Score
	})
	if e.Sec() >= end && !b.Frozen {
		b.Frozen = true
		if err = writePrivate(world, chaosExploreRankKey, b); err != nil {
			return nil, err
		}
	}
	result := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, r := range rows {
		row := map[string]any{"playerId": r.Player, "value": strconv.FormatInt(r.Score, 10), "rank": int64(i + 1)}
		if r.Player == actor.ID {
			raw, er := json.Marshal(row)
			if er != nil {
				return nil, er
			}
			result.RankMsg.MyRank = int64(i + 1)
			result.RankMsg.MyValue = strconv.FormatInt(r.Score, 10)
			result.RankMsg.MyRankMsg = string(raw)
		}
		if i < 100 {
			list = append(list, row)
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	result.RankMsg.RankList = string(raw)
	return result, nil
}
