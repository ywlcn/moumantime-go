package gameplay

import "shiguang/pkg/storage"

func IsRocketCompletionShopOffer(mid int64) bool { return completionShopHasOffer(841, mid) }

// Caller locks both the authoritative universe and actor in TransactionMany.
// A display flag or cached qualification on the actor cannot grant eligibility.
func (e *Engine) RocketCompletionShopBuy(world, actor *storage.Role, args map[string]any) (any, error) {
	if world == nil || actor == nil || actor.ID <= 0 || Get(actor, 1061) <= 0 || world.Account != RocketExploreWorldAccount(Get(actor, 1061)) || Get(actor, Key(2004, 8034)) <= 0 || !e.RocketExploring() {
		return nil, Deny("rocket exploration shop unavailable")
	}
	u, err := e.rocketUniverse(world)
	if err != nil {
		return nil, err
	}
	p := u.Players[actor.ID]
	if !u.Frozen || p == nil || p.ID != actor.ID || p.Server != Get(actor, 1061) {
		return nil, Deny("rocket pioneer required")
	}
	return e.buyCompletionShopOffer(actor, 841, args)
}
