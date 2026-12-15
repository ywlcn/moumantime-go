package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampPlotEvent struct {
	ID                          string
	RoleID, PlotID, Count, Time int64
	Claimed                     map[int64]bool
}
type SixCampHomeGuild struct {
	NextID, Exp int64
	Events      []*SixCampPlotEvent
	Sent        map[int64]int64
	Names       map[int64]string
}
type SixCampHomeRole struct {
	LastMS, PlotCount, Joined int64
	Boxes                     map[int64]bool
	Fame                      map[int64]int64
	Remainder                 map[int64]int64
}

func (e *Engine) sixCampHomeState(shared, actor *storage.Role) (*SixCampHomeGuild, *SixCampHomeRole, string, string, error) {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, nil, "", "", err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil, nil, "", "", Deny("six camp home entry required")
	}
	key := fmt.Sprintf("six-camp:home:%d:%d", v.Period, g.ID)
	h, err := readPrivate[*SixCampHomeGuild](shared, key)
	if err != nil {
		return nil, nil, "", "", err
	}
	if h == nil {
		h = &SixCampHomeGuild{Events: []*SixCampPlotEvent{}, Sent: map[int64]int64{}}
	}
	if h.Sent == nil {
		h.Sent = map[int64]int64{}
	}
	if h.Names == nil {
		h.Names = map[int64]string{}
	}
	r, err := readPrivate[*SixCampHomeRole](actor, key)
	if err != nil {
		return nil, nil, "", "", err
	}
	if r == nil {
		r = &SixCampHomeRole{Boxes: map[int64]bool{}, Fame: map[int64]int64{}, Remainder: map[int64]int64{}}
	}
	return h, r, key, key, nil
}

func (e *Engine) SixCampHomeInitialize(shared, actor *storage.Role) error {
	_, r, _, key, err := e.sixCampHomeState(shared, actor)
	if err != nil {
		return err
	}
	u, er := ReadUnions(shared)
	if er != nil {
		return er
	}
	joined := u.ForRole(actor.ID).Members[actor.ID].Joined
	if r.LastMS == 0 || r.Joined != joined {
		r.LastMS = e.sixCampNowMS()
		r.Joined = joined
		return writePrivate(actor, key, r)
	}
	return nil
}

// Run immediately before each ownership event and once at the final world time.
// Integer-minute remainders survive heartbeats and ownership changes.
func (e *Engine) sixCampHomeSettle(shared *storage.Role, players map[string]*storage.Role, atMS int64) error {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	until := (v.Period + 6*86400) * 1000
	if atMS > until {
		atMS = until
	}
	// City identities are static; ownership is rebuilt once per group/event.
	// Avoid repeatedly projecting every map tile into every player's attributes.
	cityIDs := map[int64]int64{}
	for _, cfg := range e.Config.Tables["SixCampTile"] {
		city, id := cfg.N("city"), cfg.N("tid")
		if cfg.N("mapType") == 1 && city > 0 && (cityIDs[city] == 0 || id < cityIDs[city]) {
			cityIDs[city] = id
		}
	}
	ownedByGroup := map[int64]map[int64][]int64{}
	for _, actor := range players {
		g := u.ForRole(actor.ID)
		if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID {
			continue
		}
		key := fmt.Sprintf("six-camp:home:%d:%d", v.Period, g.ID)
		r, er := readPrivate[*SixCampHomeRole](actor, key)
		if er != nil {
			return er
		}
		if r == nil {
			r = &SixCampHomeRole{Boxes: map[int64]bool{}, Fame: map[int64]int64{}, Remainder: map[int64]int64{}}
		}
		if r.LastMS == 0 {
			r.LastMS = atMS
			r.Joined = g.Members[actor.ID].Joined
			if er = writePrivate(actor, key, r); er != nil {
				return er
			}
		}
		joined := g.Members[actor.ID].Joined
		if r.Joined != joined {
			r.Joined = joined
			r.LastMS = atMS
			if er = writePrivate(actor, key, r); er != nil {
				return er
			}
		}
		if atMS <= r.LastMS {
			continue
		}
		group := v.Unions[g.ID].Group
		owned := ownedByGroup[group]
		if owned == nil {
			initial := map[int64]int64{}
			for uid, reg := range v.Unions {
				if guild := u.Guilds[uid]; reg.Group == group && guild != nil && len(guild.Members) > 0 {
					initial[e.Config.Get("SixCampType", reg.Camp).N("city")] = reg.Camp
				}
			}
			state, er := readPrivate[*SixCampTilesState](shared, fmt.Sprintf("six-camp:tiles:%d:%d", v.Period, group))
			if er != nil {
				return er
			}
			owned = map[int64][]int64{}
			for city, id := range cityIDs {
				camp := initial[city]
				if state != nil && state.Rows[id] != nil {
					camp = state.Rows[id].Camp
				}
				if camp > 0 {
					owned[camp] = append(owned[camp], id)
				}
			}
			ownedByGroup[group] = owned
		}
		for _, id := range owned[v.Unions[g.ID].Camp] {
			total := r.Remainder[id] + atMS - r.LastMS
			r.Fame[id] += total / 60000
			r.Remainder[id] = total % 60000
		}
		r.LastMS = atMS
		if er = writePrivate(actor, key, r); er != nil {
			return er
		}
	}
	return nil
}

func sixCampHomeLevel(exp int64) int64 {
	if exp >= 100 {
		return 2
	}
	return 1
}
func sixCampHomeCanReceive(h *SixCampHomeGuild, r *SixCampHomeRole) bool {
	return h.Exp >= 100 && !r.Boxes[1] || h.Exp >= 200 && !r.Boxes[2]
}

func (e *Engine) SixCampHome(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	h, r, key, roleKey, err := e.sixCampHomeState(shared, actor)
	if err != nil {
		return nil, err
	}
	save := func(out any) (any, error) {
		if er := writePrivate(shared, key, h); er != nil {
			return nil, er
		}
		return out, writePrivate(actor, roleKey, r)
	}
	award := NewAward()
	switch op {
	case "plotInfo":
		notices := []any{}
		for _, event := range h.Events {
			status := int64(0)
			if event.Claimed[actor.ID] {
				status = 1
			}
			notices = append(notices, map[string]any{"id": event.ID, "roleId": event.RoleID, "plotId": event.PlotID, "time": event.Time, "status": status, "rewardedCount": len(event.Claimed)})
		}
		return save(map[string]any{"lv": sixCampHomeLevel(h.Exp), "exp": h.Exp, "canReceive": sixCampHomeCanReceive(h, r), "plotCount": r.PlotCount, "noticeInfo": notices})
	case "sendPlot":
		count := args.N("sendNum")
		plotID := args.N("plotId")
		if (plotID != 110193 && plotID != 110100 && plotID != 110101) || count < 1 || count > 100 || len(h.Events) >= 1000 {
			return nil, Deny("invalid or full six camp plot ledger")
		}
		if err = Spend(actor, plotID, count); err != nil {
			return nil, err
		}
		if err = e.Grant(actor, award, 101000, count); err != nil {
			return nil, err
		}
		h.NextID++
		h.Exp += count
		h.Sent[actor.ID] += count
		h.Names[actor.ID], _ = actor.Attributes["7001"].(string)
		h.Events = append(h.Events, &SixCampPlotEvent{ID: fmt.Sprint(h.NextID), RoleID: actor.ID, PlotID: plotID, Count: count, Time: e.Sec(), Claimed: map[int64]bool{actor.ID: true}})
		return save(map[string]any{"awardData": award, "plotCount": r.PlotCount})
	case "getSendPlotReward":
		id, ok := args["id"].(string)
		if !ok || id == "" {
			return nil, Deny("invalid plot id")
		}
		if id == "0" && r.PlotCount < 10 {
			return nil, Deny("six camp quick consultation locked")
		}
		count := int64(0)
		for _, event := range h.Events {
			if (event.ID == id || id == "0") && !event.Claimed[actor.ID] {
				event.Claimed[actor.ID] = true
				count++
			}
		}
		if count == 0 {
			return nil, Deny("six camp plot already consulted or missing")
		}
		if err = e.Grant(actor, award, 101000, count); err != nil {
			return nil, err
		}
		h.Exp += count
		r.PlotCount += count
		return save(map[string]any{"awardData": award, "plotCount": r.PlotCount})
	case "getBoxReward":
		count := int64(0)
		for level := int64(1); level <= 2; level++ {
			if h.Exp >= level*100 && !r.Boxes[level] {
				r.Boxes[level] = true
				count += level
			}
		}
		if count == 0 {
			return nil, Deny("six camp stage reward unavailable")
		}
		if err = e.Grant(actor, award, 110193, count); err != nil {
			return nil, err
		}
		return save(map[string]any{"awardData": award, "canReceive": sixCampHomeCanReceive(h, r), "lv": sixCampHomeLevel(h.Exp), "exp": h.Exp})
	case "sendPlotRecord":
		ids := []int64{}
		for id := range h.Sent {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		rows := []any{}
		for _, id := range ids {
			counts := map[int64]int64{}
			for _, event := range h.Events {
				if event.RoleID == id {
					counts[event.PlotID] += event.Count
				}
			}
			records := []any{}
			for _, itemID := range []int64{110193, 110100, 110101} {
				records = append(records, map[string]any{"itemId": itemID, "itemNum": counts[itemID]})
			}
			rows = append(rows, map[string]any{"roleId": id, "playerName": h.Names[id], "recordList": records})
		}
		return save(map[string]any{"sendPlotRecordList": rows})
	case "reputationInfo", "receiveReputationReward":
		v, u, er := e.sixCampPrepare(shared)
		if er != nil {
			return nil, er
		}
		g := u.ForRole(actor.ID)
		tiles, _, er := e.sixCampTiles(v, u, v.Unions[g.ID].Group)
		if er != nil {
			return nil, er
		}
		if er = e.SixCampProjectTiles(shared, actor, tiles); er != nil {
			return nil, er
		}
		rates := map[int64]int64{}
		for id := range r.Fame {
			rates[id] = 0
		}
		for _, raw := range tiles {
			row := gameconfig.Row(raw.(map[string]any))
			cfg := e.Config.Get("SixCampTile", row.N("tileTid"))
			if cfg.N("city") > 0 && row.N("camp") == v.Unions[g.ID].Camp {
				id, er := e.sixCampCanonicalTile(cfg.N("tid"))
				if er != nil {
					return nil, er
				}
				rates[id] = 1
			}
		}
		ids := []int64{}
		for id := range rates {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		rows := []any{}
		total := int64(0)
		for _, id := range ids {
			rows = append(rows, map[string]any{"tileTid": id, "rate": rates[id], "num": r.Fame[id]})
			total += r.Fame[id]
		}
		if op == "receiveReputationReward" {
			if total <= 0 {
				return nil, Deny("no six camp reputation accrued")
			}
			if err = e.Grant(actor, award, 110193, total); err != nil {
				return nil, err
			}
			for id := range r.Fame {
				r.Fame[id] = 0
			}
			return save(map[string]any{"awardData": award})
		}
		return save(map[string]any{"cityList": rows, "tileList": []any{}})
	default:
		return nil, Deny("unknown six camp home operation")
	}
}
