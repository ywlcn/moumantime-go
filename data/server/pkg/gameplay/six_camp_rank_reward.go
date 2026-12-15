package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

type SixCampFrozenRank struct {
	Period int64
	Rows   []SixCampPeakRankRow
}

// A valid read before participation has no group standings. The native rank
// panel still requires a rankMsg envelope; no score or award is fabricated.
func sixCampEmptyRankList() *ActivityRankListResult {
	return &ActivityRankListResult{RankMsg: ActivityRankMessage{RankList: `{"rankInfo":[]}`, MyRankMsg: "null", MyValue: "0"}}
}

func (e *Engine) SixCampRankReward(shared, actor *storage.Role, players map[string]*storage.Role, kind int64, claim bool) (any, error) {
	list, err := e.SixCampActivityRankList(shared, actor, players, kind, 147)
	if err != nil {
		return nil, err
	}
	world, unions, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	own := unions.ForRole(actor.ID)
	participated := own != nil && world.EnteredUnion[actor.ID] == own.ID
	key := fmt.Sprintf("six-camp:rank-receipt:%d", kind)
	receipt, err := readPrivate[*SixCampPeakRankReceipt](actor, key)
	if err != nil {
		return nil, err
	}
	if receipt != nil && (receipt.PlayerID != actor.ID || receipt.Account != actor.Account || receipt.RankType != kind) {
		return nil, fmt.Errorf("six camp rank receipt identity mismatch")
	}
	claimed := receipt != nil && receipt.Period == world.Period
	score, err := strconv.ParseInt(list.RankMsg.MyValue, 10, 64)
	if err != nil {
		return nil, err
	}
	rank := list.RankMsg.MyRank
	var prizes []ActivityPrize
	for _, tier := range sixCampCatalog.RankTiers {
		if participated && score > 0 && rank >= tier.Min && rank <= tier.Max {
			prizes = tier.Rewards
			break
		}
	}
	if !claim {
		if len(prizes) == 0 {
			rank = 0
		}
		actor.Set(Key(2017, 8120000+kind), claimed)
		return map[string]any{"myRank": rank, "myValue": list.RankMsg.MyValue, "reward": claimed, "param": ""}, nil
	}
	if claimed || len(prizes) == 0 || e.Sec() < world.Period+144*3600 || e.Sec() >= world.Period+168*3600 {
		return nil, Deny("six camp rank reward unavailable")
	}
	award := NewAward()
	if err = e.grantActivitySlots(actor, award, sixCampCatalogSlots(prizes), nil, 1); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, key, &SixCampPeakRankReceipt{Period: world.Period, PlayerID: actor.ID, Account: actor.Account, RankType: kind, Rank: rank}); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 8120000+kind), true)
	return map[string]any{"awardData": award, "myRank": rank}, nil
}
