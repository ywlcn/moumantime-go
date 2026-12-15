package gameplay

import "shiguang/pkg/storage"

// The client caps idle seconds and pauses while unlocking_tech is nonzero.
// Compatibility migration starts uninitialized saves now, without retroactive credit.
func (e *Engine) SyncTechExchange(r *storage.Role) {
	now, last := e.Sec(), Get(r, 17012)
	limit := e.Config.Constants.N("TECH_EXCHANGE_MAX")
	seconds := min(max(0, Get(r, 16012)), max(0, limit))
	if Get(r, Key(2004, 8)) > 0 && Get(r, Key(2004, 1021)) > 0 && Get(r, 3012) == 0 && last > 0 && now > last {
		seconds += min(now-last, max(0, limit-seconds))
	}
	r.Set(16012, seconds)
	// Preserve a future watermark so clock rollback cannot credit time twice.
	r.Set(17012, max(now, last))
}

func (e *Engine) ExchangeTechIdle(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 8)) == 0 || Get(r, Key(2004, 1021)) == 0 {
		return nil, Deny("technology exchange locked")
	}
	e.SyncTechExchange(r)
	per := e.Config.Constants.N("TECH_NORMAL_EXCHANGE")
	if Get(r, 29063) > 0 {
		per = e.Config.Constants.N("TECH_FOREVER_EXCHANGE")
	}
	if per <= 0 {
		return nil, Deny("invalid technology exchange rate")
	}
	seconds := Get(r, 16012)
	count := seconds / per
	if count == 0 {
		return nil, Deny("insufficient idle research time")
	}
	// Local simulation choice: the unique configured 60-second research card.
	award := NewAward()
	if err := e.Grant(r, award, 110008, count); err != nil {
		return nil, err
	}
	r.Set(16012, seconds-count*per)
	return award, nil
}
