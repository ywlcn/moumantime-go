package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

const TransportActivityID int64 = 847

type transportState struct {
	Period, Draws, Given, Currency, Favor   int64
	TaskDay, TaskDailyDraws, TaskDailyGiven int64
	Goods, Buys                             map[int64]int64
	Logs                                    []map[string]any
}

func transportDefinition() ActivityDefinition {
	return activityDefinitionByID(847)
}

func (e *Engine) TransportUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, TransportActivityID); err != nil {
		return err
	}
	if id%100000 == 6317 {
		region := e.Config.Get("TransportRegion", id/100000)
		if region == nil || value < 0 || value > 1 {
			return Deny("invalid transport area animation flag")
		}
		if value == 1 {
			st, err := e.transportState(r)
			if err != nil {
				return err
			}
			if previous := region.N("unlock_require_area"); previous > 0 && e.transportCollected(st, previous) < region.N("unlock_require_count") {
				return Deny("transport area animation locked")
			}
		}
		r.Set(id, value == 1)
		return nil
	}
	if id%100000 == 5317 {
		item := id / 100000
		st, err := e.transportState(r)
		if err != nil {
			return err
		}
		if e.Config.Get("TransportSpecialty", item) == nil || value < 0 || value > 1 || value == 1 && st.Goods[item] <= 0 {
			return Deny("invalid transport new tag")
		}
		r.Set(id, value == 1)
		return nil
	}
	if id != 4317 || value != TransportActivityID {
		return Deny("invalid transport activity display")
	}
	r.Set(id, value)
	return nil
}
func (e *Engine) transportState(r *storage.Role) (transportState, error) {
	st, err := readPrivate[transportState](r, "transport:v1")
	if err != nil {
		return st, err
	}
	p, _, _ := e.activityPeriod()
	if st.Period != p {
		st = transportState{Period: p}
	}
	if day := (e.Sec() + 28800) / 86400; st.TaskDay != day {
		st.TaskDay, st.TaskDailyDraws, st.TaskDailyGiven = day, 0, 0
	}
	if st.Goods == nil {
		st.Goods = map[int64]int64{}
	}
	if st.Buys == nil {
		st.Buys = map[int64]int64{}
	}
	if st.Logs == nil {
		st.Logs = []map[string]any{}
	}
	return st, nil
}
func (e *Engine) transportCollected(st transportState, region int64) int64 {
	n := int64(0)
	for _, raw := range e.Config.Get("TransportRegion", region).A("specialty_list") {
		if st.Goods[gameconfig.Number(raw)] > 0 {
			n++
		}
	}
	return n
}
func (e *Engine) TransportProject(r *storage.Role) error {
	if Get(r, Key(2004, 8012)) == 0 {
		return nil
	}
	st, err := e.transportState(r)
	if err != nil {
		return err
	}
	r.Set(1317, TransportActivityID)
	r.Set(3317, st.Draws)
	r.Set(12317, st.Currency)
	r.Set(15317, st.Favor)
	r.Set(19317, st.Given)
	r.Set(20317, st.Draws > 0)
	p, err := e.activityProgress(r, 847)
	if err != nil {
		return err
	}
	total := int64(0)
	for _, row := range e.Config.Tables["TransportRegion"] {
		id := row.N("tid")
		r.Set(Key(16317, id), st.Buys[id])
		n := e.transportCollected(st, id)
		p.Progress[id] = n
		total += n
	}
	for _, row := range e.Config.Tables["TransportSpecialty"] {
		id := row.N("tid")
		r.Set(Key(2317, id), st.Goods[id])
	}
	p.Progress[8] = total
	p.Progress[9] = st.Favor
	p.Progress[10] = st.Favor
	if err = saveActivityProgress(r, 847, p); err != nil {
		return err
	}
	return writePrivate(r, "transport:v1", st)
}
func (e *Engine) transportGiftValue(item int64) (int64, int64, error) {
	s := e.Config.Get("TransportSpecialty", item)
	if s == nil {
		return 0, 0, Deny("not a specialty")
	}
	q := e.Config.Get("Item", item).N("quality")
	index := q - 2
	if q == 5 && s.B("is_rare") {
		index = 4
	}
	if q == 6 {
		index = 5
	}
	if index < 0 || index > 5 {
		return 0, 0, Deny("unknown specialty quality")
	}
	v := []int64{1, 2, 4, 8, 12, 20}[index]
	if e.Config.Get("TransportRegion", s.N("region")).B("is_advanced") {
		v *= 2
	}
	return v, v, nil
}
func (e *Engine) Transport(r *storage.Role, op string, region, count int64, high bool, gifts map[int64]int64, noticeRooms ...*storage.Role) (any, error) {
	if _, err := e.genericDefinition(r, 847); err != nil {
		return nil, err
	}
	st, err := e.transportState(r)
	if err != nil {
		return nil, err
	}
	switch op {
	case "enter":
		if err = e.TransportProject(r); err != nil {
			return nil, err
		}
		return map[string]any{"activityId": TransportActivityID, "totalBuyCount": st.Draws}, nil
	case "drawLog":
		return st.Logs, nil
	case "draw":
		if !e.activityOpen() || (count != 1 && count != 5 && count != 10) || high && count != 1 || count > 1 && st.Draws < 10 {
			return nil, Deny("invalid transport count")
		}
		original := e.Config.Get("TransportRegion", region)
		if original == nil || original.B("is_advanced") {
			return nil, Deny("invalid origin region")
		}
		if prev := original.N("unlock_require_area"); prev > 0 && e.transportCollected(st, prev) < original.N("unlock_require_count") {
			return nil, Deny("region locked")
		}
		row := original
		if high {
			row = e.Config.Get("TransportRegion", 7)
			if err = Spend(r, original.N("extra_cost_item"), original.N("extra_cost_count")); err != nil {
				return nil, err
			}
		}
		if err = Spend(r, row.N("cost_item"), row.N("cost_count")*count); err != nil {
			return nil, err
		}
		pool := row.A("specialty_list")
		if len(pool) == 0 {
			return nil, Deny("empty specialty pool")
		}
		awards := []*Award{}
		highList := []bool{}
		goods := []map[string]int64{}
		for i := int64(0); i < count; i++ {
			index, er := randomBelow(int64(len(pool)))
			if er != nil {
				return nil, er
			}
			id := gameconfig.Number(pool[index])
			award := NewAward()
			if er = e.Grant(r, award, id, 1); er != nil {
				return nil, er
			}
			st.Goods[id]++
			// Local rule: announce actual quality 5/6 specialties only.
			// Native Boolean(string) requires an empty ordinary-region marker.
			if len(noticeRooms) > 0 && e.Config.Get("Item", id).N("quality") >= 5 {
				special := ""
				if high {
					special = "1"
				}
				if er = e.appendActivityNotice(noticeRooms[0], r, "1005-847", 17, fmt.Sprintf("%d|%d|%s|%d", r.ID, region, special, id), []any{}); er != nil {
					return nil, er
				}
			}
			entry := map[string]int64{fmt.Sprint(id): 1}
			extra := false
			if !high {
				roll, er := randomBelow(10)
				if er != nil {
					return nil, er
				}
				if roll == 0 {
					ticket := original.N("extra_cost_item")
					if er = e.Grant(r, award, ticket, 1); er != nil {
						return nil, er
					}
					entry[fmt.Sprint(ticket)] = 1
					extra = true
				}
			}
			awards = append(awards, award)
			highList = append(highList, extra)
			goods = append(goods, entry)
		}
		st.Draws += count
		st.TaskDailyDraws += count
		st.Buys[row.N("tid")] += count
		log := map[string]any{"count": count, "time": e.Sec() * 1000, "goods": goods}
		st.Logs = append([]map[string]any{log}, st.Logs...)
		if len(st.Logs) > 100 {
			st.Logs = st.Logs[:100]
		}
		if err = writePrivate(r, "transport:v1", st); err != nil {
			return nil, err
		}
		if err = e.TransportProject(r); err != nil {
			return nil, err
		}
		return map[string]any{"awardData": awards, "highList": highList}, nil
	case "giveGift":
		if !e.activityOpen() || len(gifts) == 0 || len(gifts) > 60 {
			return nil, Deny("invalid gifts")
		}
		ids := []int64{}
		for id, n := range gifts {
			if n < 1 || n > 10000 || Get(r, Key(13005, id)) < n {
				return nil, Deny("gift shortage")
			}
			if _, _, er := e.transportGiftValue(id); er != nil {
				return nil, er
			}
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		award := NewAward()
		for _, id := range ids {
			n := gifts[id]
			coin, favor, _ := e.transportGiftValue(id)
			if err = Spend(r, id, n); err != nil {
				return nil, err
			}
			if err = e.Grant(r, award, 171364, coin*n); err != nil {
				return nil, err
			}
			if err = e.Grant(r, award, 171365, favor*n); err != nil {
				return nil, err
			}
			st.Given += n
			st.TaskDailyGiven += n
			st.Currency += coin * n
			st.Favor += favor * n
		}
		if err = writePrivate(r, "transport:v1", st); err != nil {
			return nil, err
		}
		if err = e.TransportProject(r); err != nil {
			return nil, err
		}
		return award, nil
	}
	return nil, Deny("unknown transport operation")
}
func (e *Engine) decorateTransport(d ActivityDefinition, detail map[string]any) {
	if d.ID != 847 {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	params := []any{}
	// Uniform selection within each original region; quality weights shown by the
	// client equal the exact original pool composition (including rare variants).
	weights := func(region int64) string {
		w := make([]int, 6)
		for _, id := range e.Config.Get("TransportRegion", region).A("specialty_list") {
			item := gameconfig.Number(id)
			q := e.Config.Get("Item", item).N("quality")
			index := q - 2
			if q == 5 && e.Config.Get("TransportSpecialty", item).B("is_rare") {
				index = 4
			}
			if q == 6 {
				index = 5
			}
			w[index]++
		}
		parts := []string{}
		for _, n := range w {
			parts = append(parts, strconv.Itoa(n))
		}
		return strings.Join(parts, "|")
	}
	for _, kv := range [][2]string{{"TRADE_QUALITY_REGULAR_REWARD", "1|2|4|8|12|20"}, {"TRADE_QUALITY_REGULAR_HEART", "1|2|4|8|12|20"}, {"TRADE_QUALITY_SPECIAL_REWARD", "2|4|8|16|24|40"}, {"TRADE_QUALITY_SPECIAL_HEART", "2|4|8|16|24|40"}, {"TRADE_LOTTERY", "10|10|10|10"}, {"TRADE_MULTI_COUNT", "1|5|10"}, {"ONE_KEY_GIVING", "10"}, {"TRADE_QUALITY_REGULAR_FAKE", weights(1)}, {"TRADE_QUALITY_SPECIAL_FAKE", weights(7)}, {"TRADE_QUALITY_REGULAR_FAKE_EXTRA", "171302=1:0"}, {"TRADE_QUALITY_SPECIAL_FAKE_EXTRA", "171302=1:0"}} {
		params = append(params, map[string]any{"param": kv[0], "value": kv[1]})
	}
	common["paramConfig"] = params
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		id := row["conditionId"].(int64)
		if id <= 7 {
			row["type"] = int64(461)
			row["param"] = []string{fmt.Sprint(d.Conditions[id-1].Target), fmt.Sprint(id)}
		} else if id == 8 {
			row["type"] = int64(462)
		} else {
			row["type"] = int64(460)
			row["extendParam"] = fmt.Sprintf("%d|1", id-8)
		}
	}
	for _, raw := range common["mallConfig"].([]any) {
		mall := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		mall["shopType"] = 321
		// The native daily gift page filters param[0] to 1 or 2.
		mall["param"] = "1"
	}
}
