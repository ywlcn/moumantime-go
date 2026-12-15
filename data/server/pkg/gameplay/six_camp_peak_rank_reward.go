package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

type SixCampPeakRankReceipt struct {
	Period, PlayerID, RankType, Rank, Amount int64
	Account                                  string
}

func sixCampPeakRankRewardAmount(kind, rank, score int64) int64 {
	if score <= 0 {
		return 0
	}
	if kind == 1 {
		return specialRankAmount("SixPeakPlayer", rank)
	}
	if kind == 2 {
		return specialRankAmount("SixPeakUnion", rank)
	}
	return 0
}
func sixCampPeakAllRankConfigs() []any {
	out := sixCampPeakKingConfigs()
	for _, kind := range []int64{1, 2} {
		key := "SixPeakPlayer"
		title := "军功排行"
		if kind == 2 {
			key = "SixPeakUnion"
			title = "势力排行"
		}
		for i, r := range specialActivities.RankTiers[key] {
			out = append(out, map[string]any{"activityId": 815, "id": kind*100 + int64(i+1), "type": kind, "title": title, "desc": "", "rewards": fmt.Sprintf("101000=%d", r[2]), "masterRewards": fmt.Sprintf("101000=%d", r[2]), "params": fmt.Sprintf("%d|%d|0|0", r[0], r[1])})
		}
	}
	return out
}
func (e *Engine) SixCampPeakRankReward(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	kind := args.N("rankType")
	if kind != 1 && kind != 2 {
		return nil, Deny("unknown peak rank reward")
	}
	out, err := e.SixCampPeakRankList(shared, actor, players, gameconfig.Row{"activityId": args.N("activityId"), "rankType": kind, "bigRankType": 227})
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	rank := out.RankMsg.MyRank
	score, err := strconv.ParseInt(out.RankMsg.MyValue, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid peak rank score: %w", err)
	}
	amount := sixCampPeakRankRewardAmount(kind, rank, score)
	key := fmt.Sprintf("six-camp-peak:rank-receipt:%d", kind)
	receipt, err := readPrivate[*SixCampPeakRankReceipt](actor, key)
	if err != nil {
		return nil, err
	}
	if receipt != nil && (receipt.PlayerID != actor.ID || receipt.Account != actor.Account || receipt.RankType != kind) {
		return nil, fmt.Errorf("peak rank receipt identity mismatch")
	}
	claimed := receipt != nil && receipt.Period == start
	if op == "peakRankState" {
		actor.Set(Key(2017, 815*10000+kind), claimed)
		eligibleRank := rank
		if amount == 0 {
			eligibleRank = 0
		}
		return map[string]any{"myRank": eligibleRank, "myValue": out.RankMsg.MyValue, "reward": claimed, "param": ""}, nil
	}
	if op != "peakRankClaim" || amount == 0 || claimed || e.Sec() <= start+144*3600+60 {
		return nil, Deny("peak rank reward unavailable")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, amount); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, key, &SixCampPeakRankReceipt{Period: start, PlayerID: actor.ID, RankType: kind, Rank: rank, Amount: amount, Account: actor.Account}); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 815*10000+kind), true)
	return map[string]any{"awardData": award, "myRank": rank}, nil
}
