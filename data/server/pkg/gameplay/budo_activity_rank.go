package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// The activity reward panel uses rank 801; standings are the same branch-owned
// real scores returned by the Budo melee query, never role power or demo rows.
func (e *Engine) BudoActivityRank(world, actor *storage.Role, op string, args map[string]any) (any, error) {
	if Get(actor, Key(2004, 5070)) == 0 {
		return nil, Deny("budo locked")
	}
	field := "rankTid"
	if op == "rankState" || op == "getCommonRankReward" {
		field = "rankType"
	}
	tid, ok := activityNumber(args[field])
	if !ok || tid != 801 {
		return nil, Deny("invalid budo rank")
	}
	if raw, exists := args["param"]; exists && raw != nil {
		n, ok := activityNumber(raw)
		if !ok || n != 0 {
			return nil, Deny("invalid budo rank partition")
		}
	}
	begin, end, show := e.activityPeriod()
	if e.Sec() < begin || e.Sec() >= show {
		return nil, Deny("budo rank closed")
	}
	tournament, err := readPrivate[BudoLocalTournament](world, BudoLocalKey)
	if err != nil {
		return nil, err
	}
	if tournament.Begin != 0 && tournament.Begin == begin && tournament.Server != Get(actor, 1061) {
		return nil, Deny("budo rank server mismatch")
	}
	rows := []RankRow{}
	mine, value := int64(0), int64(0)
	if tournament.Begin == begin {
		player := tournament.Players[actor.ID]
		if player != nil && player.Account != actor.Account {
			return nil, Deny("budo rank identity mismatch")
		}
		if player != nil {
			for _, p := range tournament.Players {
				if p != nil && p.Branch == player.Branch && p.Score > 0 {
					rows = append(rows, RankRow{ID: p.ID, Score: p.Score})
				}
			}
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
		if rows[i].ID == actor.ID {
			mine = rows[i].Rank
			value = rows[i].Score
		}
	}
	claim, err := readPrivate[struct {
		Period  int64
		Claimed bool
	}](actor, "budo:rank801-claim:v1")
	if err != nil {
		return nil, err
	}
	if claim.Period != begin {
		claim.Period = begin
		claim.Claimed = false
	}
	switch op {
	case "getRank":
		count := int64(100)
		if raw, exists := args["count"]; exists {
			var ok bool
			count, ok = activityNumber(raw)
			if !ok || count < 1 || count > 200 {
				return nil, Deny("invalid budo rank count")
			}
		}
		return &RankResult{List: rows[:min(len(rows), int(count))], MyRank: mine, MyValue: value}, nil
	case "rankState":
		return map[string]any{"myRank": mine, "reward": claim.Claimed}, nil
	case "getRankReward", "getCommonRankReward":
		if e.Sec() < end || mine < 1 || mine > 100 || claim.Claimed {
			return nil, Deny("budo rank reward unavailable")
		}
		award := NewAward()
		for _, prize := range genericRankRewards(mine) {
			if err = e.Grant(actor, award, prize.Item, prize.Count); err != nil {
				return nil, err
			}
		}
		claim.Claimed = true
		if err = writePrivate(actor, "budo:rank801-claim:v1", claim); err != nil {
			return nil, err
		}
		actor.Set(Key(2017, BudoActivityID*10000+801), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": award, "myRank": mine}, nil
		}
		return award, nil
	}
	return nil, Deny("unsupported budo rank operation")
}
