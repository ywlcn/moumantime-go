package gameplay

import "shiguang/pkg/storage"

const goldFleetRechargeKey = "tong-bao-gold-fleet:v1"

type goldFleetRechargeProgress struct {
	Day   int64
	Count int64
}

// rechargeGoldFleet grants the native inventory package, not a launched fleet.
// Call only inside TongBaoRecharge's cloned role transaction. Recharge credit
// and delivery belong to the caller; this helper does not emit fleet push 2130.
// The personal MallConfig daily limit is separate from SeaGold's union summon
// counter. The client allows inventory purchase without union membership;
// actual fleet creation continues to enforce SeaGold's union qualifications.
func (e *Engine) rechargeGoldFleet(r *storage.Role) (*Award, error) {
	row := e.Config.Get("MallConfig", 140003810)
	if row == nil || row.N("shopType") != 914 || row.N("price") != 328 || row.N("rechargeId") != 328 || row.N("buyLimit") != 3 || row.N("buyLimitType") != 1 {
		return nil, Deny("unsupported gold fleet recharge configuration")
	}
	price := e.Config.Get("RechargePrice", 328)
	if price == nil || price.N("tong_bao") != 328 {
		return nil, Deny("invalid gold fleet recharge price")
	}
	// Reuse the preview's native reward parsing and both module unlock checks.
	preview, err := e.SeaGoldRechargePreview(r)
	if err != nil {
		return nil, err
	}
	p, err := readPrivate[goldFleetRechargeProgress](r, goldFleetRechargeKey)
	if err != nil {
		return nil, err
	}
	day := (e.Sec() + 8*3600) / 86400
	if p.Day > day || p.Count < 0 {
		return nil, Deny("invalid gold fleet recharge progress")
	}
	if p.Day != day {
		p = goldFleetRechargeProgress{Day: day}
	}
	if p.Count >= row.N("buyLimit") {
		return nil, Deny("gold fleet package daily purchase limit")
	}
	if err = Spend(r, 101035, price.N("tong_bao")); err != nil {
		return nil, err
	}
	award := NewAward()
	for i, attr := range preview.IDs {
		if err = e.Grant(r, award, attr/100000, preview.Counts[i]); err != nil {
			return nil, err
		}
	}
	p.Count++
	if err = writePrivate(r, goldFleetRechargeKey, p); err != nil {
		return nil, err
	}
	return award, nil
}
