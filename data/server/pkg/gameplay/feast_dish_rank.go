package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Native DishTypeRank consumes rankMsgList rather than the personal rankInfo
// envelope. Scores use the same committed hosted-banquet counts as title UI.
func (e *Engine) FeastDishRankDisplay(actor *storage.Role, roles []*storage.Role) (*ActivityRankListResult, error) {
	if _, err := e.genericDefinition(actor, FeastActivityID); err != nil {
		return nil, err
	}
	players, _, err := e.genericParticipants(actor, roles, FeastActivityID)
	if err != nil {
		return nil, err
	}
	groups := []any{}
	for _, typ := range e.Config.Tables["FeastDishType"] {
		scores := map[int64]int64{}
		total := int64(0)
		for _, r := range players {
			for _, banquet := range e.Config.Tables["FeastOpen"] {
				if banquet.N("type") == typ.N("tid") {
					scores[r.ID] += Get(r, Key(12316, banquet.N("tid"))) * banquet.N("score")
				}
			}
			total += scores[r.ID]
		}
		rows := []ActivityRankListRow{}
		for id, score := range scores {
			if score > 0 {
				rows = append(rows, ActivityRankListRow{PlayerID: id, Value: strconv.FormatInt(score, 10)})
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := scores[rows[i].PlayerID], scores[rows[j].PlayerID]
			return a > b || a == b && rows[i].PlayerID < rows[j].PlayerID
		})
		mine := int64(0)
		for i := range rows {
			rows[i].Rank = int64(i + 1)
			if rows[i].PlayerID == actor.ID {
				mine = rows[i].Rank
			}
		}
		groups = append(groups, map[string]any{"type": typ.N("tid"), "rankInfo": rows, "myRank": mine, "myValue": strconv.FormatInt(scores[actor.ID], 10), "totalScore": total})
	}
	b, err := json.Marshal(map[string]any{"rankMsgList": groups})
	if err != nil {
		return nil, err
	}
	return &ActivityRankListResult{RankMsg: ActivityRankMessage{RankList: string(b), MyValue: "0", MyRankMsg: "null"}}, nil
}
