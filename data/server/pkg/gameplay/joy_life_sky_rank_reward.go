package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

type joySkyRankReceipt struct {
	Period, PlayerID, Kind, Rank, Value, Amount int64
	Account                                     string
}

type joySkyRankFinal struct {
	Period, PlayerID, Kind, Rank, Value int64
	Account, Param                      string
}

func joySkyRankRewardAmount(tid, rank, value int64) int64 {
	limit := int64(100)
	if tid == 1205 {
		limit = 4
	}
	if tid != 1201 && tid != 1204 && tid != 1205 || rank < 1 || rank > limit || value <= 0 {
		return 0
	}
	if rank == 1 {
		return 4
	}
	if rank <= 3 {
		return 2
	}
	return 1
}

// Original custom reward amounts are unavailable; the local schedule is shared
// by display and grant. It never synthesizes participation or rank scores.
func joySkyRankConfigs() []any {
	out := []any{}
	for _, tid := range []int64{1201, 1204, 1205} {
		limit := int64(100)
		if tid == 1205 {
			limit = 4
		}
		for i, band := range [][3]int64{{1, 1, 4}, {2, 3, 2}, {4, limit, 1}} {
			out = append(out, map[string]any{"activityId": 817, "id": tid*10 + int64(i+1), "type": tid, "title": "排行奖励", "desc": "", "rewards": fmt.Sprintf("101000=%d", band[2]), "masterRewards": fmt.Sprintf("101000=%d", band[2]), "params": fmt.Sprintf("%d|%d|0|0", band[0], band[1])})
		}
	}
	return out
}

func (e *Engine) JoyLifeSkyRankReward(world, actor *storage.Role, roles map[string]*storage.Role, tid int64, claim bool) (any, error) {
	if tid != 1201 && tid != 1204 && tid != 1205 {
		return nil, Deny("unknown civilization reward rank")
	}
	start, end, show := e.activityPeriod()
	if e.Sec() >= show {
		return nil, Deny("civilization rank reward expired")
	}
	var rank, value int64
	param := "0"
	if tid == 1201 {
		out, _, er := e.joySkyPowerRank(world, actor, roles, tid, 0, false)
		if er != nil {
			return nil, er
		}
		v := out.(*ActivityRankListResult)
		rank = v.RankMsg.MyRank
		value, er = strconv.ParseInt(v.RankMsg.MyValue, 10, 64)
		if er != nil {
			return nil, er
		}
	} else {
		out, er := e.JoyLifeSkyBattleRank(world, actor, tid, 100, "rankState")
		if er != nil {
			return nil, er
		}
		v := out.(map[string]any)
		rank, value, param = v["myRank"].(int64), v["myValue"].(int64), v["param"].(string)
	}
	// Gameplay mutations close at end; freeze the resulting real rank on the
	// participant's first settlement read, independently from the claim receipt.
	if e.Sec() >= end {
		key := fmt.Sprintf("joy-life:civilization:817:rank-final:%d", tid)
		final, err := readPrivate[*joySkyRankFinal](actor, key)
		if err != nil {
			return nil, err
		}
		if final != nil && (final.PlayerID != actor.ID || final.Account != actor.Account || final.Kind != tid) {
			return nil, fmt.Errorf("civilization final rank identity mismatch")
		}
		if final == nil || final.Period != start {
			final = &joySkyRankFinal{Period: start, PlayerID: actor.ID, Kind: tid, Rank: rank, Value: value, Account: actor.Account, Param: param}
			if err = writePrivate(actor, key, final); err != nil {
				return nil, err
			}
		}
		rank, value, param = final.Rank, final.Value, final.Param
	}
	amount := joySkyRankRewardAmount(tid, rank, value)
	if tid == 1205 && param != "1" {
		amount = 0
	}
	key := fmt.Sprintf("joy-life:civilization:817:rank-receipt:%d", tid)
	old, er := readPrivate[*joySkyRankReceipt](actor, key)
	if er != nil {
		return nil, er
	}
	if old != nil && (old.PlayerID != actor.ID || old.Account != actor.Account || old.Kind != tid) {
		return nil, fmt.Errorf("civilization rank receipt identity mismatch")
	}
	got := old != nil && old.Period == start
	if !claim {
		actor.Set(Key(2017, 817*10000+tid), got)
		return map[string]any{"myRank": rank, "myValue": value, "reward": got, "param": param}, nil
	}
	if e.Sec() < end || got || amount <= 0 {
		return nil, Deny("civilization rank reward unavailable")
	}
	award := NewAward()
	if er = e.Grant(actor, award, 101000, amount); er != nil {
		return nil, er
	}
	if er = writePrivate(actor, key, &joySkyRankReceipt{Period: start, PlayerID: actor.ID, Kind: tid, Rank: rank, Value: value, Amount: amount, Account: actor.Account}); er != nil {
		return nil, er
	}
	actor.Set(Key(2017, 817*10000+tid), true)
	return award, nil
}

// JoyLifeSkyRankConfigs is the shared display/grant schedule for the pending 817 bootstrap.
func JoyLifeSkyRankConfigs() []any { return joySkyRankConfigs() }
