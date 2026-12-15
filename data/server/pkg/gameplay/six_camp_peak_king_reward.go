package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampPeakKingClaim struct {
	Period, PlayerID int64
	Account          string
}

func sixCampPeakKingConfigs() []any {
	out := []any{}
	for n := int64(1); n <= 4; n++ {
		member, leader := specialFixedReward("KingOther"), specialFixedReward("KingOther")*specialFixedReward("KingLeaderMultiplier")
		if n == 1 {
			member, leader = specialFixedReward("King"), specialFixedReward("King")*specialFixedReward("KingLeaderMultiplier")
		}
		out = append(out, map[string]any{"activityId": 815, "id": 15010 + n, "type": 1501, "title": "封号奖励", "desc": "", "rewards": fmt.Sprintf("101000=%d", member), "masterRewards": fmt.Sprintf("101000=%d", leader), "params": fmt.Sprintf("%d|%d|%d|0", n, n, n)})
	}
	return out
}

func (e *Engine) SixCampPeakKingRank(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 815 || args.N("rankType") != 1501 {
		return nil, Deny("unknown peak title rank")
	}
	if _, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": 815}); err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	st, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	var rank, sovereign int64
	if st != nil && st.Period == start && st.ImperialSettledAt == start+144*3600 && g != nil {
		qualified := false
		for i, c := range st.Candidates {
			if i >= 12 {
				break
			}
			if c.UnionID == g.ID {
				for _, id := range c.Members {
					if id == actor.ID {
						qualified = true
						break
					}
				}
			}
		}
		entry, ok := v.Entered[actor.ID]
		qualified = qualified && ok && entry.Account == actor.Account && entry.Union == g.ID
		if qualified {
			for _, r := range st.Records {
				if r.UnionID != g.ID {
					continue
				}
				tier := map[int64]int64{1: 1, 11: 2, 12: 3, 13: 4}[r.CityTid]
				if tier > 0 && (rank == 0 || tier < rank) {
					rank, sovereign = tier, r.PlayerID
				}
			}
		}
	}
	claim, err := readPrivate[*SixCampPeakKingClaim](actor, "six-camp-peak:king-claim")
	if err != nil {
		return nil, err
	}
	claimed := claim != nil && claim.Period == start
	if claimed && (claim.PlayerID != actor.ID || claim.Account != actor.Account) {
		return nil, fmt.Errorf("peak title reward identity mismatch")
	}
	if op == "peakKingRankState" {
		actor.Set(Key(2017, 815*10000+1501), claimed)
		return map[string]any{"myRank": rank, "myValue": fmt.Sprint(rank), "reward": claimed, "param": ""}, nil
	}
	if op != "peakKingClaim" || rank == 0 || claimed || e.Sec() <= start+144*3600+60 {
		return nil, Deny("peak title reward unavailable")
	}
	amount := specialFixedReward("KingOther")
	if rank == 1 {
		amount = specialFixedReward("King")
	}
	if actor.ID == sovereign {
		amount *= specialFixedReward("KingLeaderMultiplier")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, amount); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "six-camp-peak:king-claim", &SixCampPeakKingClaim{Period: start, PlayerID: actor.ID, Account: actor.Account}); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 815*10000+1501), true)
	return map[string]any{"awardData": award, "myRank": rank}, nil
}
