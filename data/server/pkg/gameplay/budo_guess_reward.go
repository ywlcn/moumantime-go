package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const BudoActivityID int64 = 864
const BudoGuessSettlementKey = "budo:guess-settlement:864"

// Only an authoritative tournament settlement producer may persist this
// ledger. No request creates rounds, winners, guesses, or payout amounts.
type BudoGuessSettlements struct {
	Begin, End, Session int64
	Rounds              map[string]*BudoGuessRound
}
type BudoGuessRound struct {
	Stage, Round, SettledAt, ClaimBegin, ClaimEnd int64
	Players                                       map[int64]*BudoGuessEntitlement
}
type BudoGuessEntitlement struct {
	Account  string
	RightNum int64
	Rewards  []BudoGuessRewardItem
}
type BudoGuessRewardItem struct{ Item, Count int64 }
type budoGuessClaims struct {
	Begin, Session int64
	Claimed        map[string]bool
}
type BudoGuessRewardResult struct {
	RightNum int64 `json:"rightNum" msgpack:"rightNum"`
	Reward   Award `json:"reward" msgpack:"reward"`
}

// Claim only a previously settled, account-bound entitlement. Call inside
// TransactionMany(world, actor); grants and the one-claim invariant commit together.
func (e *Engine) BudoGuessReward(world, actor *storage.Role, activity, stage, round int64) (any, error) {
	if activity != BudoActivityID || stage < 1 || stage > 2 || round < 1 || round > 9007199254740991 || actor.ID <= 0 || actor.Account == "" || Get(actor, Key(2004, 5070)) == 0 {
		return nil, Deny("budo guessing unavailable")
	}
	if err := e.BudoLocalAdvanceSettlement(world); err != nil {
		return nil, err
	}
	ledger, err := readPrivate[BudoGuessSettlements](world, BudoGuessSettlementKey)
	if err != nil {
		return nil, err
	}
	now := e.Sec()
	if ledger.Begin <= 0 || ledger.End <= ledger.Begin || ledger.Session <= 0 || now < ledger.Begin || now >= ledger.End {
		return nil, Deny("budo authoritative settlement unavailable")
	}
	key := fmt.Sprintf("%d/%d", stage, round)
	r := ledger.Rounds[key]
	if r == nil || r.Stage != stage || r.Round != round || r.SettledAt < ledger.Begin || r.SettledAt > now || r.ClaimBegin < r.SettledAt || r.ClaimEnd <= r.ClaimBegin || r.ClaimEnd > ledger.End || now < r.ClaimBegin || now >= r.ClaimEnd {
		return nil, Deny("budo round not claimable")
	}
	entitlement := r.Players[actor.ID]
	if entitlement == nil || entitlement.Account != actor.Account || entitlement.RightNum < 0 || entitlement.RightNum > 9007199254740991 || len(entitlement.Rewards) == 0 || len(entitlement.Rewards) > 100 {
		return nil, Deny("budo guess entitlement missing")
	}
	claims, err := readPrivate[budoGuessClaims](actor, "budo:guess-claims:864")
	if err != nil {
		return nil, err
	}
	if claims.Begin != ledger.Begin || claims.Session != ledger.Session {
		claims = budoGuessClaims{Begin: ledger.Begin, Session: ledger.Session, Claimed: map[string]bool{}}
	}
	if claims.Claimed == nil {
		claims.Claimed = map[string]bool{}
	}
	if claims.Claimed[key] {
		return nil, Deny("budo guess reward already claimed")
	}
	// Validate the entire ledger before any award mutation.
	for _, item := range entitlement.Rewards {
		if item.Item <= 0 || item.Count <= 0 || item.Count > 9007199254740991 || e.Config.Get("Item", item.Item) == nil {
			return nil, Deny("invalid budo settled reward")
		}
	}
	award := Award{IDs: []int64{}, Counts: []int64{}}
	for _, item := range entitlement.Rewards {
		if err = e.Grant(actor, &award, item.Item, item.Count); err != nil {
			return nil, err
		}
	}
	claims.Claimed[key] = true
	if err = writePrivate(actor, "budo:guess-claims:864", claims); err != nil {
		return nil, err
	}
	return BudoGuessRewardResult{RightNum: entitlement.RightNum, Reward: award}, nil
}
