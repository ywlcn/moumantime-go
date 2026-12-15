package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

type rocketRankScore struct {
	Period, Score, Best int64
	Planet              map[string]any
}
type rocketRankClaims struct {
	Period int64
	Ranks  map[int64]bool
}

func (e *Engine) RocketRank(r *storage.Role, roles []*storage.Role, op string, args map[string]any) (any, error) {
	if Get(r, Key(2004, 8034)) == 0 {
		return nil, Deny("rocket ranking locked")
	}
	field := "rankTid"
	if op == "rankState" || op == "getCommonRankReward" {
		field = "rankType"
	}
	rank, ok := activityNumber(args[field])
	if !ok || rank < 2810 || rank > 2812 {
		return nil, Deny("invalid rocket ranking")
	}
	if raw, exists := args["param"]; exists && raw != nil {
		if n, ok := activityNumber(raw); !ok || n != 0 {
			return nil, Deny("unsupported rocket partition")
		}
	}
	start, makeEnd, end, _ := e.RocketWindow()
	claims, err := readPrivate[rocketRankClaims](r, "rocket-rank-claims:v1")
	if err != nil {
		return nil, err
	}
	if claims.Period != start {
		claims = rocketRankClaims{Period: start}
	}
	if claims.Ranks == nil {
		claims.Ranks = map[int64]bool{}
	}
	rows := []RankRow{}
	seen := map[int64]bool{}
	for _, x := range append([]*storage.Role{r}, roles...) {
		if x.ID <= 0 || seen[x.ID] || Get(x, 1061) != Get(r, 1061) || Get(x, Key(2004, 8034)) == 0 {
			continue
		}
		seen[x.ID] = true
		var score int64
		if rank == 2810 {
			score, err = e.RocketMakeScore(x)
		} else {
			var s rocketRankScore
			s, err = readPrivate[rocketRankScore](x, "rocket-explore-rank:v1")
			if s.Period == start {
				score = s.Score
				if rank == 2812 {
					score = s.Best
				}
			}
		}
		if err != nil {
			return nil, err
		}
		if score > 0 {
			rows = append(rows, RankRow{ID: x.ID, Score: score})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score != rows[j].Score {
			return rows[i].Score > rows[j].Score
		}
		return rows[i].ID < rows[j].ID
	})
	mine, value := int64(0), int64(0)
	for i := range rows {
		rows[i].Rank = int64(i + 1)
		if rows[i].ID == r.ID {
			mine, value = rows[i].Rank, rows[i].Score
		}
	}
	switch op {
	case "getRank":
		count := int64(100)
		if raw, exists := args["count"]; exists {
			var valid bool
			count, valid = activityNumber(raw)
			if !valid || count < 1 || count > 200 {
				return nil, Deny("invalid rocket rank count")
			}
		}
		return &RankResult{List: rows[:min(len(rows), int(count))], MyRank: mine, MyValue: value}, nil
	case "rankState":
		return map[string]any{"myRank": mine, "reward": claims.Ranks[rank]}, nil
	case "getRankReward", "getCommonRankReward":
		cut := end
		if rank == 2810 {
			cut = makeEnd
		}
		if e.Sec() < cut || claims.Ranks[rank] || mine < 1 || mine > 100 {
			return nil, Deny("rocket rank reward unavailable")
		}
		a := NewAward()
		for _, prize := range genericRankRewards(mine) {
			if err = e.Grant(r, a, prize.Item, prize.Count); err != nil {
				return nil, err
			}
		}
		claims.Ranks[rank] = true
		if err = writePrivate(r, "rocket-rank-claims:v1", claims); err != nil {
			return nil, err
		}
		r.Set(Key(2017, RocketActivityID*10000+rank), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": a, "myRank": mine}, nil
		}
		return a, nil
	}
	return nil, Deny("unsupported rocket rank operation")
}
func (e *Engine) RocketRankList(r *storage.Role, roles []*storage.Role, rank int64, worlds ...*storage.Role) (*ActivityRankListResult, error) {
	if rank == 1 {
		rank = 2810
	}
	v, err := e.RocketRank(r, roles, "getRank", map[string]any{"rankTid": rank})
	if err != nil {
		return nil, err
	}
	res := v.(*RankResult)
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyRank: res.MyRank, MyValue: fmt.Sprint(res.MyValue), MyRankMsg: "null"}}
	list := []any{}
	players := map[int64]*storage.Role{}
	for _, x := range roles {
		if x != nil {
			players[x.ID] = x
		}
	}
	players[r.ID] = r
	var universe rocketUniverse
	if len(worlds) > 0 {
		universe, err = e.rocketUniverse(worlds[0])
		if err != nil {
			return nil, err
		}
	}
	for _, x := range res.List {
		row := map[string]any{"playerId": x.ID, "rank": x.Rank, "value": fmt.Sprint(x.Score)}
		if rank == 2812 {
			snapshot, er := readPrivate[rocketRankScore](players[x.ID], "rocket-explore-rank:v1")
			if er != nil {
				return nil, er
			}
			row["planet"] = snapshot.Planet
			if p := universe.Players[x.ID]; p != nil {
				var best *rocketPlanet
				for _, id := range p.Planets {
					v := universe.Planets[id]
					if best == nil || v.Score > best.Score {
						best = v
					}
				}
				if best != nil {
					row["planet"] = rocketPlanetView(universe, best)
				}
			}
		}
		list = append(list, row)
		if x.ID == r.ID {
			b, _ := json.Marshal(row)
			out.RankMsg.MyRankMsg = string(b)
		}
	}
	if rank != 2812 {
		last := int64(0)
		if len(res.List) > 0 {
			last = res.List[len(res.List)-1].Score
		}
		for i := 0; len(list) < activityRankCatalog.DisplaySize; i++ {
			list = append(list, map[string]any{"playerId": activityDisplayRobot(i), "rank": len(list) + 1, "value": fmt.Sprint(displayRobotScore(i, last, len(res.List) > 0))})
		}
	}
	b, err := json.Marshal(map[string]any{"rankInfo": list})
	out.RankMsg.RankList = string(b)
	return out, err
}
