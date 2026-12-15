package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

const yanFireGiftsKey = "yanFire:gifts:v1"

type YanFireGift struct {
	ID                        string
	Sender, Item, Count, Time int64
	Eligible                  map[int64]bool
	Claimed                   map[int64]bool
}
type YanFireGiftCamp struct {
	Exp         int64
	Gifts       []*YanFireGift
	LevelClaims map[int64]int64
	Sent        map[int64]map[int64]int64
}
type YanFireGifts struct {
	Period, Sequence int64
	Camps            map[int64]*YanFireGiftCamp
}

func yanFireGifts(shared *storage.Role, period int64) (*YanFireGifts, error) {
	w, err := readPrivate[*YanFireGifts](shared, yanFireGiftsKey)
	if err != nil {
		return nil, err
	}
	if w == nil || w.Period != period {
		w = &YanFireGifts{Period: period, Camps: map[int64]*YanFireGiftCamp{}}
	}
	return w, nil
}
func yanFireGiftCamp(w *YanFireGifts, camp int64) *YanFireGiftCamp {
	c := w.Camps[camp]
	if c == nil {
		c = &YanFireGiftCamp{Gifts: []*YanFireGift{}, LevelClaims: map[int64]int64{}, Sent: map[int64]map[int64]int64{}}
		w.Camps[camp] = c
	}
	return c
}
func yanFireGiftLevel(exp int64) int64 {
	if exp >= 30 {
		return 3
	}
	if exp >= 10 {
		return 2
	}
	return 1
}
func yanFireGiftEnergy(item int64) int64 {
	switch item {
	case 161004:
		return 100
	case 161005:
		return 50
	case 161006:
		return 10
	}
	return 0
}
func yanFireGiftBoxCount(c *YanFireGiftCamp, id int64) int64 {
	level := yanFireGiftLevel(c.Exp)
	got := max(int64(1), c.LevelClaims[id])
	count := int64(0)
	if level >= 2 && got < 2 {
		count += 10
	}
	if level >= 3 && got < 3 {
		count += 20
	}
	return count
}
func yanFireGiftAvailable(shared *storage.Role, period, camp, actor int64) (bool, error) {
	w, err := yanFireGifts(shared, period)
	if err != nil {
		return false, err
	}
	c := w.Camps[camp]
	return c != nil && yanFireGiftBoxCount(c, actor) > 0, nil
}
func (e *Engine) YanFireGiftCommand(shared, actor *storage.Role, op string, id, item, count int64, claimID string) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if e.Sec() < period+34*3600 || e.Sec() >= period+107*3600 {
		return nil, Deny("camp gifts outside activity window")
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	guild := roster.member(actor)
	if guild == nil || guild.Camp < 1 || guild.Camp > 3 {
		return nil, Deny("no weekly camp")
	}
	w, err := yanFireGifts(shared, period)
	if err != nil {
		return nil, err
	}
	c := yanFireGiftCamp(w, guild.Camp)
	var out any
	switch op {
	case "sendPlot":
		energy := yanFireGiftEnergy(item)
		if energy == 0 || count <= 0 || count > 100 || e.Sec() >= period+106*3600 {
			return nil, Deny("invalid camp gift contribution")
		}
		if len(c.Gifts) >= 10000 || w.Sequence >= 9007199254740991 || c.Exp > 9007199254740991-count*energy {
			return nil, Deny("camp contribution capacity exceeded")
		}
		if err = Spend(actor, item, count); err != nil {
			return nil, err
		}
		eligible := map[int64]bool{}
		for _, g := range roster.Unions {
			if g.Camp == guild.Camp {
				for _, member := range g.Members {
					eligible[member.ID] = true
				}
			}
		}
		if !eligible[actor.ID] {
			return nil, Deny("sender missing from frozen camp")
		}
		w.Sequence++
		gift := &YanFireGift{ID: fmt.Sprintf("%d-%d", period, w.Sequence), Sender: actor.ID, Item: item, Count: count, Time: e.Sec() * 1000, Eligible: eligible, Claimed: map[int64]bool{}}
		c.Gifts = append(c.Gifts, gift)
		c.Exp += energy * count
		if c.Sent[actor.ID] == nil {
			c.Sent[actor.ID] = map[int64]int64{}
		}
		c.Sent[actor.ID][item] += count
		out = map[string]any{"id": gift.ID, "exp": c.Exp, "lv": yanFireGiftLevel(c.Exp), "sendNum": count}
	case "plotInfo":
		notices := []any{}
		for _, gift := range c.Gifts {
			if !gift.Eligible[actor.ID] {
				continue
			}
			status := int64(0)
			if gift.Claimed[actor.ID] {
				status = 1
			} else if e.Sec()*1000 >= gift.Time+12*3600*1000 {
				status = 2
			}
			notices = append(notices, map[string]any{"id": gift.ID, "roleId": gift.Sender, "plotId": gift.Item, "sendNum": gift.Count, "time": gift.Time, "status": status, "rewardedCount": len(gift.Claimed)})
		}
		out = map[string]any{"noticeInfo": notices, "exp": c.Exp, "lv": yanFireGiftLevel(c.Exp), "canReceive": yanFireGiftBoxCount(c, actor.ID)}
	case "sendPlotRecord":
		ids := []int64{}
		for id := range c.Sent {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, sender := range ids {
			records := []any{}
			for _, tid := range []int64{161004, 161005, 161006} {
				records = append(records, map[string]any{"itemId": tid, "itemNum": c.Sent[sender][tid]})
			}
			list = append(list, map[string]any{"roleId": sender, "recordList": records})
		}
		out = map[string]any{"sendPlotRecordList": list}
	case "getSendPlotReward":
		// The original client always sends string "0" for collect-all.
		if claimID != "0" {
			return nil, Deny("invalid collect-all identifier")
		}
		pending := []*YanFireGift{}
		receive := map[int64]int64{}
		total := int64(0)
		for _, gift := range c.Gifts {
			if gift.Eligible[actor.ID] && !gift.Claimed[actor.ID] && e.Sec()*1000 < gift.Time+12*3600*1000 {
				pending = append(pending, gift)
				receive[gift.Item] += gift.Count
				total += gift.Count * yanFireGiftEnergy(gift.Item) / 10
			}
		}
		if len(pending) == 0 {
			return nil, Deny("no unclaimed camp gifts")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, total); err != nil {
			return nil, err
		}
		for _, gift := range pending {
			gift.Claimed[actor.ID] = true
		}
		out = map[string]any{"awardData": award, "receiveMap": receive}
	case "getBoxReward":
		amount := yanFireGiftBoxCount(c, actor.ID)
		if amount == 0 {
			return nil, Deny("no unclaimed camp level reward")
		}
		award := NewAward()
		if err = e.grantYanFireInventory(actor, award, 161002, amount); err != nil {
			return nil, err
		}
		c.LevelClaims[actor.ID] = yanFireGiftLevel(c.Exp)
		out = map[string]any{"awardData": award}
	default:
		return nil, Deny("unknown camp gift operation")
	}
	if err = writePrivate(shared, yanFireGiftsKey, w); err != nil {
		return nil, err
	}
	return out, nil
}
