package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) FourSeaRankDisplay(world, actor *storage.Role, typ int64) (*ActivityRankListResult, error) {
	out, err := e.fourSeaRankDisplay(world, actor, typ)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(actor, 866)
	if err != nil {
		return nil, err
	}
	actor.Set(Key(3017, 8660000+typ), out.RankMsg.MyRank)
	actor.Set(Key(2017, 8660000+typ), p.Claim[fmt.Sprintf("fourSeaRank:%d", typ)])
	return out, nil
}

// Caller locks the world and actor together. Exploration and membership stop at
// endTime, so committed world standings remain stable through the claim window.
func (e *Engine) FourSeaRankReward(world, actor *storage.Role, typ int64, claim bool) (any, error) {
	view, err := e.FourSeaRankDisplay(world, actor, typ)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(actor, 866)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("fourSeaRank:%d", typ)
	rank := view.RankMsg.MyRank
	if !claim {
		return map[string]any{"myRank": rank, "myValue": view.RankMsg.MyValue, "reward": p.Claim[key]}, nil
	}
	_, end, show := e.activityPeriod()
	if e.Sec() < end || e.Sec() >= show || p.Claim[key] {
		return nil, Deny("fourSea reward not settled or already claimed")
	}
	prizes := genericRankRewards(rank)
	if len(prizes) == 0 {
		return nil, Deny("fourSea rank not eligible")
	}
	award := NewAward()
	for _, prize := range prizes {
		if err = e.Grant(actor, award, prize.Item, prize.Count); err != nil {
			return nil, err
		}
	}
	p.Claim[key] = true
	if err = saveActivityProgress(actor, 866, p); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 8660000+typ), true)
	return award, nil
}
