package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Only battle rounds produce daily merits. No polling or login score is added.
func yanFireRecordDayScore(b *YanFireBattle, id, at, score int64) {
	if score <= 0 {
		return
	}
	c := yanFireCombat(b)
	yanFireRestoreDayScores(b)
	day := (at+28800)/86400 - (b.Period+34*3600+28800)/86400 + 1
	if day < 1 || day > 4 {
		return
	}
	if c.DayScores[day] == nil {
		c.DayScores[day] = map[int64]int64{}
	}
	c.DayScores[day][id] += score
}
func yanFireSortedScores(scores map[int64]int64) []RankRow {
	rows := []RankRow{}
	for id, n := range scores {
		if n > 0 {
			rows = append(rows, RankRow{ID: id, Score: n, Param: "0000"})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score != rows[j].Score {
			return rows[i].Score > rows[j].Score
		}
		return rows[i].ID < rows[j].ID
	})
	for i := range rows {
		rows[i].Rank = int64(i + 1)
	}
	return rows
}
func (e *Engine) YanFireScoreboardCommand(shared, actor *storage.Role, op string, id, camp, round, tile int64, names map[int64]string) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	mine := roster.member(actor)
	if mine == nil {
		return nil, Deny("not in frozen roster")
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	c := yanFireCombat(b)
	yanFireRestoreDayScores(b)
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	switch op {
	case "getTileScoreRank":
		if e.Config.Get("YanFireCity", tile) == nil {
			return nil, Deny("unknown city")
		}
		rows := []any{}
		myRank := int64(0)
		if f := c.Fights[tile]; f != nil {
			for _, r := range yanFireSortedScores(f.Scores) {
				rows = append(rows, map[string]any{"key": r.ID, "value": r.Score, "value2": f.Camps[r.ID]})
				if r.ID == actor.ID {
					myRank = r.Rank
				}
			}
		}
		return map[string]any{"myRank": myRank, "playerScoreRank": rows}, nil
	case "getDayScore":
		if camp < 1 || camp > 3 {
			return nil, Deny("unknown camp")
		}
		days := []int64{0, 0, 0, 0}
		scores := map[int64]int64{}
		for _, g := range roster.Unions {
			if g.Camp != camp {
				continue
			}
			for pid := range g.Members {
				scores[pid] = c.Scores[pid]
				for day := int64(1); day <= 4; day++ {
					days[day-1] += c.DayScores[day][pid]
				}
			}
		}
		rows := []any{}
		for _, r := range yanFireSortedScores(scores) {
			rows = append(rows, map[string]any{"roleId": r.ID, "name": names[r.ID], "rank": r.Rank, "score": r.Score})
		}
		return map[string]any{"scoreList": days, "playerRankList": rows}, nil
	case "getCampRank":
		current := (e.Sec()+28800)/86400 - (roster.Period+34*3600+28800)/86400 + 1
		if round < 1 || round > 4 || round > current {
			return nil, Deny("camp round unavailable")
		}
		scores := map[int64]int64{}
		for _, g := range roster.Unions {
			for pid := range g.Members {
				scores[g.Camp] += c.DayScores[round][pid]
			}
		}
		list := []any{}
		rank, value := int64(0), int64(0)
		for _, r := range yanFireSortedScores(scores) {
			list = append(list, map[string]any{"campId": r.ID, "campScore": r.Score})
			if r.ID == mine.Camp {
				rank, value = r.Rank, r.Score
			}
		}
		return map[string]any{"campScoreList": list, "rank": rank, "score": value}, nil
	}
	return nil, Deny("unknown scoreboard operation")
}

// Legacy ledgers retain only their recorded rounds. Restore those exact events;
// never invent dates for the older total whose events are no longer retained.
func yanFireRestoreDayScores(b *YanFireBattle) {
	c := yanFireCombat(b)
	if c.DayScores != nil {
		return
	}
	c.DayScores = map[int64]map[int64]int64{}
	for id, records := range c.Records {
		for _, r := range records {
			ms, ok := activityNumber(r["time"])
			if !ok {
				continue
			}
			n, ok := activityNumber(r["score"])
			if !ok || n <= 0 {
				continue
			}
			day := (ms/1000+28800)/86400 - (b.Period+34*3600+28800)/86400 + 1
			if day < 1 || day > 4 {
				continue
			}
			if c.DayScores[day] == nil {
				c.DayScores[day] = map[int64]int64{}
			}
			c.DayScores[day][id] += n
		}
	}
}
