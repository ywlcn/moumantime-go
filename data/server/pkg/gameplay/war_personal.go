package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarPersonalSlot struct {
	CollectRate       float64                  `json:"collectRate" msgpack:"collectRate"`
	Notified          bool                     `json:"notified" msgpack:"-"`
	CollectTotalCount int64                    `json:"collectTotalCount" msgpack:"collectTotalCount"`
	Resource          int64                    `json:"res" msgpack:"res"`
	Count             int64                    `json:"count" msgpack:"count"`
	Collected         int64                    `json:"collected" msgpack:"-"`
	Battle            *WarPersonalBattleResult `json:"battle,omitempty" msgpack:"-"`
	ID                int64                    `json:"id" msgpack:"id"`
	Event             int64                    `json:"eventTid" msgpack:"eventTid"`
	Pos               int64                    `json:"posTid" msgpack:"posTid"`
	City              int64                    `json:"eventCityTid" msgpack:"eventCityTid"`
	Finish            bool                     `json:"finish" msgpack:"finish"`
	Start             int64                    `json:"startTime" msgpack:"startTime"`
	End               int64                    `json:"endTime" msgpack:"endTime"`
	Created           int64                    `json:"created" msgpack:"-"`
}
type WarPersonalState struct {
	Bucket int64
	Slots  map[int64]*WarPersonalSlot
}

func (e *Engine) WarPersonalSync(r *storage.Role, discover bool) error {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil
	}
	if err := e.WarPersonalBattleSync(r); err != nil {
		return err
	}
	if err := e.WarFieldSync(r); err != nil {
		return err
	}
	if err := e.WarPersonalCollectSync(r); err != nil {
		return err
	}
	all, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return err
	}
	if all.Slots == nil {
		all.Slots = map[int64]*WarPersonalSlot{}
	}
	timeout := e.Config.Constants.N("WAR_GRAB_TIMEOUT_SEC")
	if timeout <= 0 {
		return Deny("personal event timeout missing")
	}
	for id, v := range all.Slots {
		if v.CollectTotalCount == 0 && v.Count > 0 {
			v.CollectTotalCount = v.Count
		}
		if v.Created+timeout <= e.Sec() {
			delete(all.Slots, id)
			r.Set(Key(11043, id), 0)
			continue
		}
		if v.End > 0 && v.End <= e.Sec() && e.Config.Get("GrabPersonalEvent", v.Event).N("type") == 201 {
			v.Finish = true
			r.Set(Key(11043, id), 0)
		}
	}
	day := (e.Sec() + 28800) / 86400
	sec := (e.Sec() + 28800) % 86400
	bucket := day * 86400
	for _, raw := range e.Config.Constants.A("WAR_GRAB_REFRESH_TIME") {
		at := gameconfig.Number(raw)
		if at <= sec && day*86400+at > bucket {
			bucket = day*86400 + at
		}
	}
	if discover && all.Bucket != bucket {
		all.Bucket = bucket
		var row gameconfig.Row
		lv := max(int64(1), Get(r, 22043))
		for _, v := range e.Config.Tables["GrabPersonalEvent"] {
			if v.N("type") == 201 && v.N("lv") <= lv && (row == nil || v.N("lv") > row.N("lv") || v.N("lv") == row.N("lv") && v.N("tid") < row.N("tid")) {
				row = v
			}
		}
		if row == nil {
			return Deny("personal visit configuration missing")
		}
		count := e.Config.Constants.N("WAR_GRAB_REFRESH_COUNT")
		if count < 1 || count > 20 {
			return Deny("personal slot cap invalid")
		}
		for id := int64(1); id <= count; id++ {
			if all.Slots[id] == nil {
				selected := row
				if id%2 == 0 || id == 5 {
					eventType := int64(202)
					if id == 5 {
						eventType = 203
					}
					selected = nil
					for _, v := range e.Config.Tables["GrabPersonalEvent"] {
						if v.N("type") == eventType && v.N("lv") <= lv && (selected == nil || v.N("lv") > selected.N("lv") || v.N("lv") == selected.N("lv") && v.N("tid") < selected.N("tid")) {
							selected = v
						}
					}
					if selected == nil {
						return Deny("battle event config missing")
					}
				}
				all.Slots[id] = &WarPersonalSlot{ID: id, Pos: id, Event: selected.N("tid"), City: Get(r, 21041), Created: e.Sec()}
				if selected.N("type") == 203 {
					all.Slots[id].Resource = gameconfig.Number(selected.A("res")[0])
					all.Slots[id].Count = gameconfig.Number(selected.A("res_count")[0])
					all.Slots[id].CollectTotalCount = all.Slots[id].Count
				}
			}
		}
	}
	ready := int64(0)
	for _, v := range all.Slots {
		if v.Finish {
			ready++
		}
	}
	r.Set(20043, ready)
	return writePrivate(r, "war:personal", all)
}
func WarPersonalSlots(r *storage.Role) ([]*WarPersonalSlot, error) {
	all, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return nil, err
	}
	out := []*WarPersonalSlot{}
	for _, v := range all.Slots {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (e *Engine) WarPersonalCommand(r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 || Get(r, Key(2004, 2013)) == 0 {
		return nil, Deny("personal events locked")
	}
	if err := e.WarPersonalSync(r, false); err != nil {
		return nil, err
	}
	all, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return nil, err
	}
	if op == "personal-callback" {
		return e.WarPersonalCallback(r, args)
	}
	if op == "personal-dispatch" && args.N("fightType") == 2 {
		return e.WarLeaderDispatch(r, args)
	}
	if op == "personal-dispatch" && args.N("fightType") == 3 {
		return e.WarFieldDispatch(r, args)
	}
	if op == "personal-dispatch" {
		id := args.N("id")
		v := all.Slots[id]
		if v == nil || v.Start != 0 || v.Finish {
			return nil, Deny("personal event unavailable")
		}
		if args.N("fightType") == 203 {
			if err := e.warPersonalCollectDispatch(r, v, args); err != nil {
				return nil, err
			}
			if err := writePrivate(r, "war:personal", all); err != nil {
				return nil, err
			}
			return true, nil
		}
		if args.N("fightType") == 202 {
			if err := e.warPersonalBattleDispatch(r, v, args); err != nil {
				return nil, err
			}
			if err := writePrivate(r, "war:personal", all); err != nil {
				return nil, err
			}
			return true, nil
		}
		if args.N("soldierType") != 0 || args.N("fightType") != 201 || args.N("cityTid") != Get(r, 21041) || len(args.A("pathList")) != 0 {
			return nil, Deny("unsupported personal dispatch")
		}
		cfg := e.Config.Get("GrabPersonalEvent", v.Event)
		if cfg == nil || cfg.N("type") != 201 {
			return nil, Deny("not a visit event")
		}
		typ := e.Config.Get("GrabEventType", 201)
		if typ == nil {
			return nil, Deny("personal event type missing")
		}
		cost := typ.N("cost_count")
		if cost > 0 {
			if err = Spend(r, e.Config.Constants.N("WAR_GRAB_ITEM"), cost); err != nil {
				return nil, err
			}
		}
		duration := e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
		if duration <= 0 {
			return nil, Deny("visit duration missing")
		}
		v.Start = e.Sec()
		v.End = e.Sec() + duration
		r.Set(Key(11043, id), v.End)
		if err = writePrivate(r, "war:personal", all); err != nil {
			return nil, err
		}
		return true, nil
	}
	if op != "personal-settle" {
		return nil, Deny("unsupported personal operation")
	}
	ids := args.A("posTidList")
	automatic := len(ids) == 0
	receipts := []WarEventReceipt{}
	if automatic {
		receipts, err = readPrivate[[]WarEventReceipt](r, "war:event-receipts")
		if err != nil {
			return nil, err
		}
		keys := []int64{}
		for id, v := range all.Slots {
			if v.Finish {
				keys = append(keys, id)
			}
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		for _, id := range keys {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 && len(receipts) == 0 || len(ids) > 20 {
		return nil, Deny("invalid personal settlement")
	}
	seen := map[int64]bool{}
	for _, raw := range ids {
		id := gameconfig.Number(raw)
		v := all.Slots[id]
		if seen[id] || v == nil || !v.Finish {
			return nil, Deny("personal event not ready")
		}
		seen[id] = true
	}
	events := []any{}
	for _, receipt := range receipts {
		events = append(events, map[string]any{"eventId": receipt.Event, "eventType": receipt.Type, "win": receipt.Win, "award": receipt.Award, "beatPlayerId": receipt.BeatPlayerID, "time": receipt.Time})
	}
	for _, raw := range ids {
		id := gameconfig.Number(raw)
		v := all.Slots[id]
		row := e.Config.Get("GrabPersonalEvent", v.Event)
		if row != nil && row.N("type") == 203 {
			if v.Collected <= 0 {
				return nil, Deny("no collected resources")
			}
			award := NewAward()
			if err = e.Grant(r, award, v.Resource, v.Collected); err != nil {
				return nil, err
			}
			events = append(events, map[string]any{"eventId": v.Event, "eventType": int64(203), "win": true, "award": award})
			delete(all.Slots, id)
			if err = e.WarPersonalProgress(r, award); err != nil {
				return nil, err
			}
			continue
		}
		if row == nil || (row.N("type") != 201 && row.N("type") != 202) || len(row.A("items")) == 0 || len(row.A("items")) != len(row.A("counts")) {
			return nil, Deny("invalid visit reward")
		}
		if row.N("type") == 202 && v.Battle == nil {
			return nil, Deny("missing durable battle result")
		}
		win := row.N("type") == 201 || v.Battle.Win
		award := NewAward()
		for i, item := range row.A("items") {
			if !win {
				break
			}
			if err = e.Grant(r, award, gameconfig.Number(item), gameconfig.Number(row.A("counts")[i])); err != nil {
				return nil, err
			}
		}
		result := map[string]any{"eventId": v.Event, "eventType": row.N("type"), "win": win, "award": award}
		if v.Battle != nil {
			result["myTeam"] = v.Battle.Own
			result["fightInfo"] = WarFightDetail{OtherTeam: v.Battle.Enemy}
		}
		events = append(events, result)
		delete(all.Slots, id)
		r.Set(Key(11043, id), 0)
		if err = e.WarPersonalProgress(r, award); err != nil {
			return nil, err
		}
	}
	if err = writePrivate(r, "war:personal", all); err != nil {
		return nil, err
	}
	if err = e.WarPersonalSync(r, false); err != nil {
		return nil, err
	}
	if automatic {
		if err = writePrivate(r, "war:event-receipts", []WarEventReceipt{}); err != nil {
			return nil, err
		}
	}
	return map[string]any{"eventList": events}, nil
}

type WarPersonalPush struct{ Account string }

func (p *WarPersonalPush) SharedAccount() string { return p.Account }
func (p *WarPersonalPush) Refresh(r *storage.Role) (int, any, error) {
	v, err := WarPersonalSlots(r)
	return 800900550, v, err
}
