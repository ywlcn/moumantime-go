package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

const FirstRechargeActivityID int64 = 107

type firstRechargePack struct {
	ID, Sort, Price, Poster, ConditionType int64
	Name                                    string
	Days                                    []string
}

type firstRechargeRecord struct {
	Bought  map[int64]int64 `json:"bought"`
	Claimed map[int64]bool  `json:"claimed"`
}

func firstRechargePacks() []firstRechargePack {
	return []firstRechargePack{
		// Poster must be ConstGame.GIANT_FIRST_CHARGE_GUIDE_GIANT (102010). Early
		// giants like 102003 have empty talent_skills and crash FirstGiant.setGiant.
		{ID: 1, Sort: 1, Price: 6, Poster: 102010, ConditionType: 27, Name: "6元首充", Days: []string{"102010=1|101005=10", "101000=300|110130=10", "100011=20000|101005=10"}},
		{ID: 2, Sort: 2, Price: 18, Poster: 103001, ConditionType: 28, Name: "18元首充", Days: []string{"103001=1|110065=20", "101000=680|101005=20", "101000=680|110130=20"}},
		{ID: 3, Sort: 3, Price: 30, Poster: 1, ConditionType: 29, Name: "30元首充", Days: []string{"101000=1280|101005=30", "101000=980|100011=30000", "101000=980|110130=30"}},
	}
}

func firstRechargePackByID(id int64) (firstRechargePack, bool) {
	for _, pack := range firstRechargePacks() {
		if pack.ID == id {
			return pack, true
		}
	}
	return firstRechargePack{}, false
}

func firstRechargeCondition(pack firstRechargePack, day int) int64 {
	return pack.ID*100 + int64(day)
}

func (e *Engine) firstRechargeMain() any {
	return map[string]any{"activityId": FirstRechargeActivityID, "type": int64(107), "childType": int64(1), "serverId": e.ServerID(), "beginShowTime": int64(1577836800000), "beginTime": int64(1577836800000), "endTime": int64(4102444800000), "endShowTime": int64(4102444800000), "settleEndTime": int64(4102444800000), "name": "首充", "sort": 2, "round": int64(1)}
}

func (e *Engine) firstRechargeRecord(r *storage.Role) (firstRechargeRecord, error) {
	record, err := readPrivate[firstRechargeRecord](r, "first-recharge:v1")
	if err != nil {
		return record, err
	}
	if record.Bought == nil {
		record.Bought = map[int64]int64{}
	}
	if record.Claimed == nil {
		record.Claimed = map[int64]bool{}
	}
	return record, nil
}

func (e *Engine) firstRechargeDay(r *storage.Role) int64 {
	trigger := Get(r, Key(1063, FirstRechargeActivityID))
	if trigger <= 0 {
		return 1
	}
	day := (e.Sec()+28800)/86400 - (trigger+28800)/86400 + 1
	if day < 1 {
		return 1
	}
	if day > 99 {
		return 99
	}
	return day
}

func (e *Engine) firstRechargeUnlocked(r *storage.Role, pack firstRechargePack) bool {
	switch pack.Sort {
	case 1:
		return true
	case 2:
		return Get(r, Key(1023, 103000)) > 0
	case 3:
		return Get(r, Key(2004, 164)) > 0
	default:
		return false
	}
}

func (e *Engine) firstRechargePayload(r *storage.Role) (map[string]any, error) {
	if Get(r, Key(2004, 1005)) == 0 {
		return nil, Deny("first recharge locked")
	}
	record, err := e.firstRechargeRecord(r)
	if err != nil {
		return nil, err
	}
	day := e.firstRechargeDay(r)
	conditions, data, malls, counts := []any{}, []any{}, []any{}, []any{}
	for _, pack := range firstRechargePacks() {
		bought := record.Bought[pack.ID] > 0
		value := int64(0)
		if bought {
			value = day
		}
		for index, rewards := range pack.Days {
			n := index + 1
			id := firstRechargeCondition(pack, n)
			conditions = append(conditions, map[string]any{"activityId": FirstRechargeActivityID, "conditionId": id, "type": pack.ConditionType, "title": "首充奖励", "desc": "购买后第{0}天可领取", "param": []string{fmt.Sprint(n)}, "rewards": rewards, "masterRewards": "", "extendParam": fmt.Sprint(pack.ID), "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
			data = append(data, map[string]any{"conditionId": id, "value": fmt.Sprint(value), "getReward": record.Claimed[id], "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
		}
		price := fmt.Sprint(pack.Price)
		malls = append(malls, map[string]any{"activityId": FirstRechargeActivityID, "fundParam": "", "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": pack.ID, "name": pack.Name, "shopType": 214, "reward": "0", "category": 1, "price": price, "rechargeId": price, "oldPrice": price, "priceAdd": 0, "isDouble": 0, "buyLimitType": 0, "buyLimit": 1, "sort": pack.Sort, "param": fmt.Sprintf("%d|%d|0|0", pack.Poster, pack.ConditionType), "onePurchaseLimit": 1}})
		count := int64(0)
		if bought {
			count = 1
		}
		counts = append(counts, map[string]any{"mallId": pack.ID, "count": count})
	}
	return map[string]any{"activityId": FirstRechargeActivityID, "detailConfig": map[string]any{"commonConfig": map[string]any{"mainConfig": e.firstRechargeMain(), "conditionConfig": conditions, "mallConfig": malls, "paramConfig": []any{}, "lotteryConfig": []any{}, "rankConfig": []any{}}, "uniqueConfig": "{}"}, "conditionDataList": data, "mallBuyCountList": counts, "playerData": "{}"}, nil
}

func (e *Engine) FirstRechargeDetail(r *storage.Role) (any, error) {
	return stampedActivityDetail(e.firstRechargePayload(r))
}

func (e *Engine) grantFirstRechargeReward(r *storage.Role, a *Award, rewards string) error {
	for _, raw := range strings.Split(rewards, "|") {
		pair := strings.Split(raw, "=")
		if len(pair) != 2 {
			return Deny("invalid first recharge reward")
		}
		var item, count int64
		if _, err := fmt.Sscan(pair[0], &item); err != nil {
			return Deny("invalid first recharge reward")
		}
		if _, err := fmt.Sscan(pair[1], &count); err != nil || count <= 0 {
			return Deny("invalid first recharge reward")
		}
		if e.Config.Get("Mate", item) != nil {
			if Get(r, Key(1023, item)) == 0 {
				if err := e.unlockMate(r, item); err != nil {
					return err
				}
			}
			a.IDs = append(a.IDs, Key(1023, item))
			a.Counts = append(a.Counts, 1)
			continue
		}
		if err := e.Grant(r, a, item, count); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) claimFirstRechargeDays(r *storage.Role, record *firstRechargeRecord, pack firstRechargePack, a *Award) error {
	day := e.firstRechargeDay(r)
	for index, rewards := range pack.Days {
		id := firstRechargeCondition(pack, index+1)
		if record.Claimed[id] || int64(index+1) > day {
			continue
		}
		if err := e.grantFirstRechargeReward(r, a, rewards); err != nil {
			return err
		}
		record.Claimed[id] = true
	}
	return nil
}

func (e *Engine) purchaseFirstRecharge(r *storage.Role, mallID int64) (*Award, error) {
	if Get(r, Key(2004, 1005)) == 0 {
		return nil, Deny("first recharge locked")
	}
	pack, ok := firstRechargePackByID(mallID)
	if !ok || !e.firstRechargeUnlocked(r, pack) {
		return nil, Deny("first recharge pack unavailable")
	}
	price := e.Config.Get("RechargePrice", pack.Price)
	if price == nil || price.N("tong_bao") != pack.Price || price.N("vip_exp") < 0 {
		return nil, Deny("invalid first recharge price")
	}
	record, err := e.firstRechargeRecord(r)
	if err != nil {
		return nil, err
	}
	if record.Bought[pack.ID] > 0 {
		return nil, Deny("first recharge pack already bought")
	}
	if err = Spend(r, 101035, price.N("tong_bao")); err != nil {
		return nil, err
	}
	if Get(r, Key(1063, FirstRechargeActivityID)) == 0 {
		r.Set(Key(1063, FirstRechargeActivityID), e.Sec())
	}
	record.Bought[pack.ID] = e.Sec()
	award := NewAward()
	if err = e.claimFirstRechargeDays(r, &record, pack, award); err != nil {
		return nil, err
	}
	bought := int64(0)
	for _, row := range firstRechargePacks() {
		if record.Bought[row.ID] > 0 {
			bought++
		}
	}
	r.Set(5015, bought)
	if err = e.creditRecharge(r, pack.Price); err != nil {
		return nil, err
	}
	if err = writePrivate(r, "first-recharge:v1", record); err != nil {
		return nil, err
	}
	return award, nil
}

func (e *Engine) firstRechargeClaim(r *storage.Role, ids []int64) (*Award, error) {
	if Get(r, Key(2004, 1005)) == 0 {
		return nil, Deny("first recharge locked")
	}
	if len(ids) == 0 || len(ids) > 9 {
		return nil, Deny("invalid first recharge rewards")
	}
	record, err := e.firstRechargeRecord(r)
	if err != nil {
		return nil, err
	}
	day := e.firstRechargeDay(r)
	seen := map[int64]bool{}
	award := NewAward()
	for _, id := range ids {
		if seen[id] {
			return nil, Deny("duplicate first recharge reward")
		}
		seen[id] = true
		pack, ok := firstRechargePackByID(id / 100)
		index := int(id % 100)
		if !ok || index < 1 || index > len(pack.Days) || record.Bought[pack.ID] == 0 || record.Claimed[id] || int64(index) > day {
			return nil, Deny("first recharge reward unavailable")
		}
		if err = e.grantFirstRechargeReward(r, award, pack.Days[index-1]); err != nil {
			return nil, err
		}
		record.Claimed[id] = true
	}
	if err = writePrivate(r, "first-recharge:v1", record); err != nil {
		return nil, err
	}
	return award, nil
}
