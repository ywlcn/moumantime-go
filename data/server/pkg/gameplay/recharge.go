package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type rechargeDay struct{ Day int64 }

func (e *Engine) RechargeSync(r *storage.Role) error {
	e.syncPurchasedPrivilegeCards(r)
	state, err := readPrivate[rechargeDay](r, "tong-bao-day:v1")
	if err != nil {
		return err
	}
	today := (e.Sec() + 8*3600) / 86400
	if state.Day != 0 && state.Day < today {
		r.Set(9015, 0)
		state.Day = today
		return writePrivate(r, "tong-bao-day:v1", state)
	}
	return nil
}

// TongBaoRecharge fulfils normal charge and explicitly bound native activity
// products, including the native month/lifetime/week privilege cards.
// Caller must run inside the role transaction; LimitedReceipt also rolls back
// engine-level refusals and deduplicates a session's sequence.
func (e *Engine) TongBaoRecharge(r *storage.Role, activityID, mallID int64, nonce string, seq int64) (any, error) {
	return e.LimitedReceipt(r, nonce, seq, "recharge.tongBaoRecharge", []int64{activityID, mallID}, func(r *storage.Role) (any, error) {
		if err := e.RechargeSync(r); err != nil {
			return nil, err
		}
		if activityID == FirstRechargeActivityID {
			return e.purchaseFirstRecharge(r, mallID)
		}
		if activityID > 0 {
			d, err := e.genericDefinition(r, activityID)
			if err != nil {
				return nil, err
			}
			o, err := offer(d, mallID)
			if err != nil {
				return nil, err
			}
			if o.RechargeID <= 0 {
				return nil, Deny("activity product is not paid")
			}
			award, err := e.GenericActivityCommand(r, activityID, "tongBaoBuy", map[string]any{"mallId": mallID, "count": int64(1)})
			if err != nil {
				return nil, err
			}
			if err = e.creditRecharge(r, o.RechargeID); err != nil {
				return nil, err
			}
			return award, nil
		}
		if activityID == 0 && mallID == 140003810 {
			award, err := e.rechargeGoldFleet(r)
			if err != nil {
				return nil, err
			}
			if err = e.creditRecharge(r, 328); err != nil {
				return nil, err
			}
			return award, nil
		}
		if activityID == 0 && privilegeCardProduct(mallID) != 0 {
			return e.purchasePrivilegeCard(r, mallID)
		}
		row := e.Config.Get("MallConfig", mallID)
		if activityID != 0 || row == nil || row.N("shopType") != 901 || row.N("buyLimit") != -1 || row.N("buyLimitType") != 0 {
			return nil, Deny("unsupported tong bao product")
		}
		price := e.Config.Get("RechargePrice", row.N("rechargeId"))
		if price == nil || price.N("tong_bao") <= 0 || price.N("vip_exp") < 0 || row.N("price") != row.N("rechargeId") {
			return nil, Deny("invalid recharge price")
		}
		reward, _ := row["reward"].(string)
		parts := strings.Split(reward, "=")
		if len(parts) != 2 || parts[0] != "101000" {
			return nil, Deny("unsupported recharge reward")
		}
		count, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || count <= 0 || count > 9007199254740991/2 {
			return nil, Deny("invalid recharge reward")
		}
		if Get(r, Key(2015, mallID)) == 0 && row.N("isDouble") == 1 {
			count *= 2
		}
		if Get(r, 1015) > 9007199254740991-price.N("vip_exp") || Get(r, 9015) > 9007199254740991-price.N("vip_exp") {
			return nil, Deny("recharge counter overflow")
		}
		if err := Spend(r, 101035, price.N("tong_bao")); err != nil {
			return nil, err
		}
		award := NewAward()
		if err := e.Grant(r, award, 101000, count); err != nil {
			return nil, err
		}
		r.Set(Key(2015, mallID), 1)
		if err := e.creditRecharge(r, row.N("rechargeId")); err != nil {
			return nil, err
		}
		return award, nil
	})
}

func (e *Engine) creditRecharge(r *storage.Role, rechargeID int64) error {
	price := e.Config.Get("RechargePrice", rechargeID)
	if price == nil || price.N("vip_exp") < 0 {
		return Deny("invalid recharge credit")
	}
	exp := price.N("vip_exp")
	if Get(r, 1015) > 9007199254740991-exp || Get(r, 9015) > 9007199254740991-exp {
		return Deny("recharge counter overflow")
	}
	r.Set(1015, Get(r, 1015)+exp)
	r.Set(9015, Get(r, 9015)+exp)
	if err := e.creditPromotionalRecharge(r, exp); err != nil {
		return err
	}
	return writePrivate(r, "tong-bao-day:v1", rechargeDay{(e.Sec() + 8*3600) / 86400})
}
