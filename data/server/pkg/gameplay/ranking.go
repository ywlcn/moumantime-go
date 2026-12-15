package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type RankRow struct {
	ID    int64  `json:"id" msgpack:"id"`
	Rank  int64  `json:"rank" msgpack:"rank"`
	Score int64  `json:"score" msgpack:"score"`
	Param string `json:"param" msgpack:"param"`
}
type RankResult struct {
	List    []RankRow `json:"list" msgpack:"list"`
	MyRank  int64     `json:"myRank" msgpack:"myRank"`
	MyValue int64     `json:"myValue" msgpack:"myValue"`
}

func (e *Engine) RankDaily(r *storage.Role) {
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["rank:vote-day"]; ok && old >= day {
		return
	}
	for _, row := range e.Config.Tables["Rank"] {
		if row.N("upvote_count") > 0 {
			r.Set(Key(1017, row.N("tid")), false)
		}
	}
	state(r)["rank:vote-day"] = day
}

// PublicRankRoles keeps accounts the client rank board can render.
// Placeholder rows from tests use other account names, and some of their
// role IDs fall outside the client's accepted range.
func PublicRankRoles(roles []*storage.Role) []*storage.Role {
	out := make([]*storage.Role, 0, len(roles))
	for _, r := range roles {
		if storage.PublicPlayerRole(r) {
			out = append(out, r)
		}
	}
	return out
}

func (e *Engine) RoleRank(actor *storage.Role, roles []*storage.Role, tid, count int64) (*RankResult, error) {
	row := e.Config.Get("Rank", tid)
	if row == nil || row.N("item") != 0 || row.B("act_rank") || count < 1 || count > 200 {
		return nil, Deny("rank scope unavailable")
	}
	if mod := row.N("mod"); mod != 0 && Get(actor, Key(2004, mod)) == 0 {
		return nil, Deny("rank locked")
	}
	if row.N("attr") == 0 && tid != 1701 {
		return nil, Deny("rank source unavailable")
	}
	result := &RankResult{List: []RankRow{}}
	week, _, _ := e.horseActivityWeek()
	for _, r := range roles {
		value := Get(r, row.N("attr"))
		if tid == 107 || tid == 109 {
			value = e.monsterRankValue(r, tid)
		}
		if tid == 115 && r.State["union-boss:day"] != (e.Sec()+28800)/86400 {
			value = 0
		}
		if row.N("init_attr") != 0 {
			value = max(0, value-Get(r, row.N("init_attr")))
		}
		if tid == 1701 {
			value = 0
			if r.State["horse:activity-week"] == week {
				value = r.State["horse:activity-score"]
			}
		}
		if r.ID == actor.ID {
			result.MyValue = value
		}
		if value <= 0 || value < row.N("min_value") {
			continue
		}
		result.List = append(result.List, RankRow{ID: r.ID, Score: value, Param: "0000"})
	}
	// Climb uses lower position numbers as better ranks. Other configured
	// counters rank descending; ties use stable role IDs as the local rule.
	sort.Slice(result.List, func(i, j int) bool {
		a, b := result.List[i], result.List[j]
		if a.Score == b.Score {
			return a.ID < b.ID
		}
		if tid == 108 {
			return a.Score < b.Score
		}
		return a.Score > b.Score
	})
	for i := range result.List {
		result.List[i].Rank = int64(i + 1)
		if result.List[i].ID == actor.ID {
			result.MyRank = int64(i + 1)
		}
	}
	limit := min(count, row.N("show_rank"))
	if limit < 1 {
		return nil, Deny("rank is not displayed")
	}
	if int64(len(result.List)) > limit {
		result.List = result.List[:limit]
	}
	return result, nil
}

func (e *Engine) RankUpvote(r *storage.Role, roles []*storage.Role, tid int64) (any, error) {
	e.RankDaily(r)
	row := e.Config.Get("Rank", tid)
	if row == nil || row.N("upvote_count") <= 0 || Get(r, Key(1017, tid)) != 0 {
		return nil, Deny("rank vote unavailable")
	}
	if tid < 200 && Get(r, Key(2004, 701)) == 0 {
		return nil, Deny("rank locked")
	}
	rank, err := e.RoleRank(r, roles, tid, 1)
	if err != nil {
		return nil, err
	}
	if len(rank.List) == 0 {
		return nil, Deny("rank has no eligible player")
	}
	a := NewAward()
	if err = e.Grant(r, a, 101000, row.N("upvote_count")); err != nil {
		return nil, err
	}
	r.Set(Key(1017, tid), true)
	return map[string]any{"awards": a, "infoId": rank.List[0].ID, "rank": 1}, nil
}
