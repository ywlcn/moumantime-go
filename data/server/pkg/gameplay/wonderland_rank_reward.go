package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

type wonderRankReceipt struct {
	Period, Player, Kind, Rank, Amount int64
	Account                            string
}

func WonderlandRankConfigs() []any {
	out := []any{}
	for _, kind := range []int64{1610, 1611} {
		for i, band := range [][3]int64{{1, 1, 4}, {2, 3, 2}, {4, 100, 1}} {
			out = append(out, map[string]any{"activityId": 819, "id": kind*10 + int64(i+1), "type": kind, "title": "排行奖励", "desc": "", "rewards": fmt.Sprintf("101000=%d", band[2]), "masterRewards": fmt.Sprintf("101000=%d", band[2]), "params": fmt.Sprintf("%d|%d|0|0", band[0], band[1])})
		}
	}
	return append(out, WonderlandBossRankConfigs()...)
}
func (e *Engine) WonderlandRankReward(world, actor *storage.Role, roles map[string]*storage.Role, kind int64, claim bool) (any, error) {
	if kind != 1610 && kind != 1611 {
		return nil, Deny("unsupported wonderland reward rank")
	}
	p, end, show := e.activityPeriod()
	if e.Sec() >= show {
		return nil, Deny("wonderland rank expired")
	}
	ranks, err := e.wonderRanks(world, actor, roles)
	if err != nil {
		return nil, err
	}
	out, err := e.WonderlandRank(world, actor, roles, kind, 0)
	if err != nil {
		return nil, err
	}
	rank := out.RankMsg.MyRank
	value, err := strconv.ParseInt(out.RankMsg.MyValue, 10, 64)
	if err != nil {
		return nil, err
	}
	eligible := rank > 0 && rank <= 100 && value > 0
	if kind == 1611 {
		unions, er := e.wonderlandUnions(world)
		if er != nil {
			return nil, er
		}
		guild := unions.ForRole(actor.ID)
		eligible = eligible && guild != nil && ranks.Eligible[actor.ID] == guild.ID && guild.Members[actor.ID].Account == actor.Account
	}
	key := fmt.Sprintf("wonderland:rank-reward:%d", kind)
	old, err := readPrivate[*wonderRankReceipt](actor, key)
	if err != nil {
		return nil, err
	}
	if old != nil && (old.Player != actor.ID || old.Account != actor.Account || old.Kind != kind) {
		return nil, Deny("wonderland rank receipt identity mismatch")
	}
	got := old != nil && old.Period == p
	if !claim {
		actor.Set(Key(2017, 819*10000+kind), got)
		if !eligible {
			rank = 0
			value = 0
		}
		return map[string]any{"myRank": rank, "myValue": value, "reward": got, "param": "0"}, nil
	}
	if e.Sec() < end || got || !eligible {
		return nil, Deny("wonderland rank reward unavailable")
	}
	amount := int64(1)
	if rank == 1 {
		amount = 4
	} else if rank <= 3 {
		amount = 2
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, amount); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, key, &wonderRankReceipt{Period: p, Player: actor.ID, Kind: kind, Rank: rank, Amount: amount, Account: actor.Account}); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 819*10000+kind), true)
	return award, nil
}
