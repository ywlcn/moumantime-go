package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

// Base JoyLife ranks have their own participation and period; never reuse the
// civilization/sky activity selectors or their account receipts.
func (e *Engine) joyLifeRankRead(world, actor *storage.Role, roles []*storage.Role, kind int64) (*RankResult, bool, error) {
	out := &RankResult{List: []RankRow{}}
	if !e.JoyLifePublished(actor) || (kind != 1201 && kind != 1204 && kind != 1205) {
		return nil, false, Deny("joy life rank unavailable")
	}
	if kind == 1201 {
		book, err := e.joyLifePowerSettlement(world, actor, roles)
		if err != nil {
			return nil, false, err
		}
		for _, r := range book.Rows {
			score, err := strconv.ParseInt(r.Value, 10, 64)
			if err != nil {
				return nil, false, err
			}
			out.List = append(out.List, RankRow{ID: r.PlayerID, Rank: r.Rank, Score: score, Param: r.Param})
			if r.PlayerID == actor.ID && book.Accounts[actor.ID] == actor.Account {
				out.MyRank, out.MyValue = r.Rank, score
			}
		}
		return out, book.Accounts[actor.ID] == actor.Account, nil
	}
	book, err := e.joyPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, false, err
	}
	if err = e.joyPVPFinalize(book); err != nil {
		return nil, false, err
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return nil, false, err
	}
	totals := map[int64]int64{}
	self := actor.ID
	eligible := false
	if kind == 1205 {
		self = 0
		if p != nil && p.Period == book.Period {
			self = p.SectID
		}
	}
	for _, round := range book.Rounds {
		if !round.Ended {
			continue
		}
		eligible = eligible || round.Eligible[actor.ID]
		values := map[int64]int64{}
		if kind == 1205 {
			values = round.CampScore
		} else {
			for id, member := range round.Members {
				if member != nil {
					values[id] = member.SeizeScore
				}
			}
		}
		for id, score := range values {
			if id <= 0 || score < 0 || score > 9007199254740991-totals[id] || kind == 1205 && id > 4 {
				return nil, false, Deny("invalid joy life battle score")
			}
			totals[id] += score
		}
	}
	out.List = yanFireSortedScores(totals)
	for _, r := range out.List {
		if r.ID == self {
			out.MyRank, out.MyValue = r.Rank, r.Score
		}
	}
	if err = writePrivate(world, joyPVPKey(Get(actor, 1061)), book); err != nil {
		return nil, false, err
	}
	return out, eligible, nil
}

func JoyLifeRankConfigs() []any {
	out := []any{}
	for _, kind := range []int64{1201, 1204, 1205} {
		for _, raw := range genericRankConfig(814, kind) {
			row := raw.(map[string]any)
			var from, to int64
			fmt.Sscanf(row["params"].(string), "%d|%d|0|0", &from, &to)
			if kind == 1205 {
				if from > 4 {
					continue
				}
				to = min(to, int64(4))
				row["params"] = fmt.Sprintf("%d|%d|0|0", from, to)
			}
			row["id"] = kind*100 + int64(len(out)+1)
			out = append(out, row)
		}
	}
	return out
}

func (e *Engine) JoyLifeRankCommand(world, actor *storage.Role, roles []*storage.Role, kind, count int64, op string) (any, error) {
	if count < 1 || count > 200 {
		return nil, Deny("invalid joy life rank count")
	}
	rank, eligible, err := e.joyLifeRankRead(world, actor, roles, kind)
	if err != nil {
		return nil, err
	}
	period, end, show := e.activityPeriod()
	key := fmt.Sprintf("joy-life:rank-reward:%d", kind)
	claimed, err := readPrivate[int64](actor, key)
	if err != nil {
		return nil, err
	}
	got := claimed == period
	actor.Set(Key(2017, 814*10000+kind), got)
	switch op {
	case "list":
		if kind != 1205 {
			return nil, Deny("invalid joy life team list")
		}
		teams := []any{}
		mine := any(nil)
		for _, r := range rank.List {
			row := map[string]any{"teamId": r.ID, "rank": r.Rank, "value": fmt.Sprint(r.Score)}
			teams = append(teams, row)
			if r.Rank == rank.MyRank {
				mine = row
			}
		}
		raw, _ := json.Marshal(map[string]any{"teamEntityList": teams})
		own, _ := json.Marshal(mine)
		return &ActivityRankListResult{RankMsg: ActivityRankMessage{RankList: string(raw), MyRank: rank.MyRank, MyValue: fmt.Sprint(rank.MyValue), MyRankMsg: string(own)}}, nil
	case "getRank":
		if int64(len(rank.List)) > count {
			rank.List = rank.List[:count]
		}
		return rank, nil
	case "rankState":
		return map[string]any{"myRank": rank.MyRank, "myValue": rank.MyValue, "reward": got}, nil
	case "getRankReward", "getCommonRankReward":
		if e.Sec() < end || e.Sec() >= show || got || !eligible || rank.MyValue <= 0 || rank.MyRank < 1 || kind == 1205 && rank.MyRank > 4 {
			return nil, Deny("joy life rank reward unavailable")
		}
		prizes := genericRankRewards(rank.MyRank)
		if len(prizes) == 0 {
			return nil, Deny("joy life rank outside reward tiers")
		}
		award := NewAward()
		for _, p := range prizes {
			if err = e.Grant(actor, award, p.Item, p.Count); err != nil {
				return nil, err
			}
		}
		if err = writePrivate(actor, key, period); err != nil {
			return nil, err
		}
		actor.Set(Key(2017, 814*10000+kind), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": award, "myRank": rank.MyRank}, nil
		}
		return award, nil
	}
	return nil, Deny("unsupported joy life rank operation")
}
