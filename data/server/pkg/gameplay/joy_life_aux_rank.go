package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

// The base JoyLife client has two more read-only tabs beyond mount allocation.
// Camp standings come from committed PVP capture scores, never practice power.
func (e *Engine) JoyLifeAuxRank(world, actor *storage.Role, kind, partition int64) (*ActivityRankListResult, error) {
	if !e.JoyLifePublished(actor) || partition != 0 || (kind != 1202 && kind != 1205) {
		return nil, Deny("joy life auxiliary rank unavailable")
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	rows := []any{}
	if kind == 1205 {
		book, err := e.joyPVPBook(world, Get(actor, 1061))
		if err != nil {
			return nil, err
		}
		totals := map[int64]int64{}
		for _, round := range book.Rounds {
			for camp, score := range round.CampScore {
				if camp < 1 || camp > 4 || score < 0 || score > 9007199254740991-totals[camp] {
					return nil, Deny("invalid joy life camp score")
				}
				totals[camp] += score
			}
		}
		p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
		if err != nil {
			return nil, err
		}
		self := int64(0)
		if p != nil && p.Period == book.Period {
			self = p.SectID
		}
		for _, rank := range yanFireSortedScores(totals) {
			row := map[string]any{"teamId": rank.ID, "rank": rank.Rank, "value": fmt.Sprint(rank.Score)}
			rows = append(rows, row)
			if rank.ID == self {
				out.RankMsg.MyRank = rank.Rank
				out.RankMsg.MyValue = fmt.Sprint(rank.Score)
				raw, _ := json.Marshal(row)
				out.RankMsg.MyRankMsg = string(raw)
			}
		}
	}
	// No local league-box contribution producer exists yet. An empty contribution
	// list is honest and lets the native empty-state UI work; no score is invented.
	raw, err := json.Marshal(map[string]any{"rankInfo": rows, "rankTemp": rows})
	out.RankMsg.RankList = string(raw)
	return out, err
}
