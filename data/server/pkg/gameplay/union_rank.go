package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) unionBossStandings(u *UnionRegistry) []RankRow {
	rows := []RankRow{}
	week := ((e.Sec()+28800)/86400 + 3) / 7
	for _, g := range u.Guilds {
		if len(g.Members) > 0 && g.BossWeek == week && g.BossWeekDamage > 0 {
			rows = append(rows, RankRow{ID: g.ID, Score: g.BossWeekDamage, Param: "0000"})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score == rows[j].Score {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Score > rows[j].Score
	})
	for i := range rows {
		rows[i].Rank = int64(i + 1)
	}
	return rows
}

func UnionPower(g *UnionData, roles []*storage.Role) int64 {
	var total int64
	for _, r := range roles {
		if member, ok := g.Members[r.ID]; ok && member.Account == r.Account {
			total += max(0, Get(r, 62099))
		}
	}
	return total
}

// Cross-server ratings are not inferred.
func (e *Engine) UnionRank(actor, shared *storage.Role, roles []*storage.Role, count int64) (*RankResult, error) {
	return e.UnionRankByTid(actor, shared, roles, 201, count)
}

func (e *Engine) UnionRankByTid(actor, shared *storage.Role, roles []*storage.Role, tid, count int64) (*RankResult, error) {
	if tid != 201 && tid != 202 {
		return nil, Deny("union rank unavailable")
	}
	if count < 1 || count > 200 {
		return nil, Deny("invalid union rank count")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	result := &RankResult{List: []RankRow{}}
	var mine int64
	if g := u.ForRole(actor.ID); g != nil {
		mine = g.ID
	}
	if tid == 202 {
		result.List = e.unionBossStandings(u)
		for _, row := range result.List {
			if row.ID == mine {
				result.MyValue, result.MyRank = row.Score, row.Rank
			}
		}
		actor.Set(35052, result.MyValue)
		actor.Set(36052, result.MyRank)
		if int64(len(result.List)) > count {
			result.List = result.List[:count]
		}
		return result, nil
	}
	for _, g := range u.Guilds {
		value := UnionPower(g, roles)
		if len(g.Members) == 0 {
			continue
		}
		result.List = append(result.List, RankRow{ID: g.ID, Score: value, Param: "0000"})
		if g.ID == mine {
			result.MyValue = value
		}
	}
	sort.Slice(result.List, func(i, j int) bool {
		a, b := result.List[i], result.List[j]
		if a.Score == b.Score {
			return a.ID < b.ID
		}
		return a.Score > b.Score
	})
	for i := range result.List {
		result.List[i].Rank = int64(i + 1)
		if result.List[i].ID == mine {
			result.MyRank = int64(i + 1)
		}
	}
	if int64(len(result.List)) > count {
		result.List = result.List[:count]
	}
	return result, nil
}

func (e *Engine) UnionRankUpvote(actor, shared *storage.Role, roles []*storage.Role) (any, error) {
	e.RankDaily(actor)
	if Get(actor, Key(1017, 201)) != 0 {
		return nil, Deny("rank vote unavailable")
	}
	rank, err := e.UnionRank(actor, shared, roles, 1)
	if err != nil {
		return nil, err
	}
	if len(rank.List) == 0 {
		return nil, Deny("rank has no eligible union")
	}
	a := NewAward()
	if err = e.Grant(actor, a, 101000, e.Config.Get("Rank", 201).N("upvote_count")); err != nil {
		return nil, err
	}
	actor.Set(Key(1017, 201), true)
	return map[string]any{"awards": a, "infoId": rank.List[0].ID, "rank": 1}, nil
}
