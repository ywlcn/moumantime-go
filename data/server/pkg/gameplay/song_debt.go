package gameplay

import "shiguang/pkg/storage"

// Native CarRepairNode offers credit only when no positive repair amount can
// be afforded and requests all occupied durability. The unpaid remainder is
// carried at face value; no interest or fictitious currency is introduced.
func (e *Engine) songRepairPayment(r *storage.Role, item, cost, fixed, count, occupied int64) (int64, error) {
	if item != 154002 || cost < 0 || fixed < 0 || Get(r, 50164) < 0 {
		return 0, Deny("invalid song repair debt")
	}
	money := Get(r, Key(13005, item))
	if money < 0 {
		return 0, Deny("invalid song repair balance")
	}
	if money >= cost {
		return 0, e.songSpendMoney(r, item, cost, false)
	}
	if count != occupied || money > fixed {
		return 0, Deny("song repair needs an affordable amount or full credit repair")
	}
	debt := cost - money
	if err := songCounter(r, 50164, debt); err != nil {
		return 0, err
	}
	if money > 0 {
		if err := e.songSpendMoney(r, item, money, false); err != nil {
			return 0, err
		}
	}
	return debt, nil
}
func songWithholdDebt(r *storage.Role, gross int64) (int64, error) {
	debt := Get(r, 50164)
	if debt < 0 || gross < 0 {
		return 0, Deny("invalid song dividend debt")
	}
	paid := min(debt, gross)
	r.Set(50164, debt-paid)
	return gross - paid, nil
}
