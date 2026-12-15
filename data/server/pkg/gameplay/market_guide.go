package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// The recovered tutorial always stocks the food stall (100002). The two
// quantities come from cfg556. Locally, resources are charged normally, while
// guideSettle completes only this reserved tutorial batch immediately.
func (e *Engine) MarketGuide(r *storage.Role, settle bool) (any, error) {
	const id int64 = 100002
	pieces := e.Config.Constants.A("MARKET_GUIDE_PIECE_LIST")
	count := Get(r, 33074)
	if Get(r, Key(2004, 990)) == 0 || Get(r, Key(5074, id)) == 0 || count < 0 {
		return nil, Deny("market tutorial locked")
	}
	pending := state(r)["market:guide-pending"]
	if settle {
		if pending == 0 {
			return map[string]any{}, nil
		}
		if err := e.settleMarket(r, id); err != nil {
			return nil, err
		}
		left := Get(r, Key(2074, id*100+1))
		if left > 0 {
			r.Set(Key(1074, id), e.Sec()-left*e.Config.Get("Market", id).N("time"))
			if err := e.settleMarket(r, id); err != nil {
				return nil, err
			}
		}
		state(r)["market:guide-pending"] = 0
		return e.MarketAward(r)
	}
	if pending != 0 {
		return map[string]any{}, nil
	}
	if count >= int64(len(pieces)) {
		return nil, Deny("market tutorial already complete")
	}
	for slot := int64(1); slot <= e.Config.Constants.N("MARKET_SLOT_LIMIT"); slot++ {
		if Get(r, Key(2074, id*100+slot)) != 0 {
			return nil, Deny("empty tutorial stall first")
		}
	}
	if err := e.MarketStock(r, id, []int64{1}, []int64{gameconfig.Number(pieces[count])}); err != nil {
		return nil, err
	}
	state(r)["market:guide-pending"] = count + 1
	r.Set(33074, count+1)
	return map[string]any{}, nil
}
