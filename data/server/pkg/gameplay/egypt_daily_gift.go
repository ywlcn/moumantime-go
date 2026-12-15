package gameplay

import "shiguang/pkg/storage"

// Local compatibility rule: the original request has no verifiable SDK receipt.
// These are capped free local daily claims, never proof of a watched advert.
func (e *Engine) ClaimEgyptDailyGift(r *storage.Role, all bool) (*Award, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	if Get(r, Key(20113, 814)) == 0 {
		return nil, Deny("Egypt temple daily gift locked")
	}
	if all {
		fun := e.Config.Get("ButlerFun", 36)
		if fun == nil {
			return nil, Deny("Egypt daily batch configuration unavailable")
		}
		if err := e.Require(r, fun["unlock_con"], 0); err != nil {
			return nil, err
		}
		if err := e.Require(r, e.Config.Get("ButlerType", fun.N("belong"))["unlock_con"], 0); err != nil {
			return nil, err
		}
	}
	limit := e.Config.Constants.N("EGYPT_PRAY_AD_COUNT")
	item := e.Config.Constants.N("EGYPT_PRAY_AD_AWARD")
	amount := e.Config.Constants.N("EGYPT_PRAY_AD_AWARD_COUNT")
	if limit <= 0 || item != 110271 || amount <= 0 {
		return nil, Deny("Egypt daily gift configuration unavailable")
	}
	if (Get(r, 16113)+28800)/86400 != (e.Sec()+28800)/86400 {
		r.Set(15113, 0)
	}
	remaining := max(0, limit-Get(r, 15113))
	n := min(int64(1), remaining)
	if all {
		n = remaining
	}
	a := NewAward()
	if n == 0 {
		return a, nil
	}
	if err := e.Grant(r, a, item, amount*n); err != nil {
		return nil, err
	}
	r.Set(15113, Get(r, 15113)+n)
	r.Set(16113, e.Sec())
	return a, nil
}
