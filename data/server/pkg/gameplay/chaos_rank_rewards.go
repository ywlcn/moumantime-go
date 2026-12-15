package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
)

// Rank rewards use the same authoritative books as the three native rankings.
// Display-only population never establishes eligibility.
func (e *Engine) ChaosRankReward(world, actor *storage.Role, roles map[string]*storage.Role, tid int64, op string) (any, error) {
	begin, end, show := e.activityPeriod()
	if actor.ID <= 0 || actor.Account == "" || Get(actor, Key(2004, 8022)) == 0 || e.Sec() < begin || e.Sec() >= show {
		return nil, Deny("chaos rank outside period")
	}
	if tid != 2210 && tid != 2211 && tid != 2212 {
		return nil, Deny("unknown chaos rank")
	}
	mine, value := int64(0), "0"
	own := false
	if tid == 2210 {
		result, err := e.ChaosExploreRank(world, actor, 0)
		if err != nil {
			return nil, err
		}
		book, err := readPrivate[*ChaosExploreRankBook](world, chaosExploreRankKey)
		if err != nil {
			return nil, err
		}
		if book != nil && book.Period == begin && book.Rows[actor.ID].Account == actor.Account {
			mine, value, own = result.RankMsg.MyRank, result.RankMsg.MyValue, true
		}
	} else {
		book, err := e.chaosFinal(world, actor, roles)
		if err != nil {
			return nil, err
		}
		roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
		if err != nil {
			return nil, err
		}
		identity := actor.ID
		if roster != nil && roster.Period == begin {
			for _, g := range roster.Guilds {
				if g != nil && g.Members[actor.ID] == actor.Account {
					own = true
					if tid == 2211 {
						identity = g.ID
					}
					break
				}
			}
		}
		rows := book.Players
		if tid == 2211 {
			rows = book.Guilds
		}
		if own {
			for i, row := range rows {
				if row.ID == identity {
					mine = int64(i + 1)
					score := row.Glory
					if tid == 2211 {
						score /= 1000
					}
					value = strconv.FormatInt(score, 10)
					break
				}
			}
		}
	}
	const key = "chaos:rank-claims:v1"
	claims, err := readPrivate[evergrandeRankClaims](actor, key)
	if err != nil {
		return nil, err
	}
	if claims.Begin != begin || claims.Claimed == nil {
		claims = evergrandeRankClaims{Begin: begin, Claimed: map[int64]bool{}}
	}
	if op == "rankState" {
		return map[string]any{"myRank": mine, "myValue": value, "reward": claims.Claimed[tid]}, nil
	}
	if op != "getRankReward" && op != "getCommonRankReward" {
		return nil, Deny("unsupported chaos rank operation")
	}
	prizes := genericRankRewards(mine)
	if e.Sec() < end || !own || claims.Claimed[tid] || len(prizes) == 0 {
		return nil, Deny("chaos rank reward unavailable")
	}
	award := NewAward()
	for _, p := range prizes {
		if err = e.Grant(actor, award, p.Item, p.Count); err != nil {
			return nil, err
		}
	}
	claims.Claimed[tid] = true
	if err = writePrivate(actor, key, claims); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 818*10000+tid), true)
	if op == "getCommonRankReward" {
		return map[string]any{"awardData": award, "myRank": mine}, nil
	}
	return award, nil
}

func chaosRankRewardConfig() []any {
	rows := []any{}
	for _, tid := range []int64{2210, 2211, 2212} {
		for _, raw := range genericRankConfig(818, tid) {
			row := raw.(map[string]any)
			row["id"] = len(rows) + 1
			rows = append(rows, row)
		}
	}
	return rows
}
