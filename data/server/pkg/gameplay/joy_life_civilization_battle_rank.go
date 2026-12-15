package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Rankings use committed closed rounds, not current unleased client positions.
func (e *Engine) JoyLifeCivilBattleRank(world, actor *storage.Role, tid, count int64, op string) (any, error) {
	if !e.JoyLifePublished(actor) || Get(actor, 16180) != 816 || (tid != 1204 && tid != 1205) || count < 1 || count > 200 {
		return nil, Deny("civilization battle rank unavailable")
	}
	if op != "getRank" && op != "rankState" && op != "list" || op == "list" && tid != 1205 || op == "getRank" && tid != 1204 {
		return nil, Deny("civilization rank operation mismatch")
	}
	start, _, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifeCivilization](actor, joyCivilKey(816))
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != start || p.Kind != 263 || p.ActivityID != 816 {
		return nil, Deny("civilization participation required")
	}
	book, err := e.joyCivilPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	if err = e.joyCivilPVPFinalize(book); err != nil {
		return nil, err
	}
	personal, camps := map[int64]int64{}, map[int64]int64{}
	eligible := false
	for _, n := range joyPVPSortedRounds(book) {
		r := book.Rounds[n]
		if !r.Ended {
			continue
		}
		eligible = eligible || r.Eligible[actor.ID]
		for id, m := range r.Members {
			if id <= 0 || m == nil || m.Camp < 101 || m.Camp > 104 || m.SeizeScore < 0 {
				return nil, Deny("invalid battle rank participant")
			}
			if personal[id] > 9007199254740991-m.SeizeScore {
				return nil, Deny("battle rank overflow")
			}
			personal[id] += m.SeizeScore
			if _, ok := camps[m.Camp]; !ok {
				camps[m.Camp] = 0
			}
		}
		for camp, score := range r.CampScore {
			if camp < 101 || camp > 104 || score < 0 || camps[camp] > 9007199254740991-score {
				return nil, Deny("invalid battle rank score")
			}
			if score > 0 {
				camps[camp] += score
			}
		}
	}
	scores, myID := personal, actor.ID
	if tid == 1205 {
		scores, myID = camps, p.SectID
	}
	rows := []RankRow{}
	for id, score := range scores {
		if score < e.Config.Get("Rank", tid).N("min_value") {
			continue
		}
		rows = append(rows, RankRow{ID: id, Score: score})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score != rows[j].Score {
			return rows[i].Score > rows[j].Score
		}
		return rows[i].ID < rows[j].ID
	})
	myRank, myValue := int64(0), int64(0)
	for i := range rows {
		rows[i].Rank = int64(i + 1)
		if rows[i].ID == myID {
			myRank, myValue = rows[i].Rank, rows[i].Score
		}
	}
	if err = writePrivate(world, joyCivilPVPKey(Get(actor, 1061)), book); err != nil {
		return nil, err
	}
	if op == "rankState" {
		param := "0"
		if eligible {
			param = "1"
		}
		return map[string]any{"myRank": myRank, "myValue": myValue, "param": param, "reward": false}, nil
	}
	if int64(len(rows)) > count {
		rows = rows[:count]
	}
	if tid == 1204 {
		return &RankResult{List: rows, MyRank: myRank, MyValue: myValue}, nil
	}
	teams := []any{}
	mine := any(nil)
	for _, r := range rows {
		v := map[string]any{"teamId": r.ID, "rank": r.Rank, "value": strconv.FormatInt(r.Score, 10)}
		teams = append(teams, v)
		if r.ID == myID {
			mine = v
		}
	}
	raw, err := json.Marshal(map[string]any{"teamEntityList": teams})
	if err != nil {
		return nil, err
	}
	myRaw, err := json.Marshal(mine)
	if err != nil {
		return nil, err
	}
	return &ActivityRankListResult{RankMsg: ActivityRankMessage{RankList: string(raw), MyRank: myRank, MyValue: strconv.FormatInt(myValue, 10), MyRankMsg: string(myRaw)}}, nil
}
