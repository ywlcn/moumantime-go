package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) WarLeaderDispatch(r *storage.Role, args gameconfig.Row) (any, error) {
	kind := args.N("soldierType")
	state := Get(r, Key(89041, kind))
	count := Get(r, Key(90041, kind))
	if kind < 1 || kind > 4 || (state != 0 && state != 8) || count <= 0 {
		return nil, Deny("leader troops unavailable")
	}
	previous := e.Config.Get("GrabLeaderEvent", Get(r, 18043))
	lv := int64(1)
	if previous != nil {
		lv = previous.N("lv") + 1
	}
	var cfg gameconfig.Row
	for _, v := range e.Config.Tables["GrabLeaderEvent"] {
		if v.N("lv") == lv && v.N("round") <= Get(r, 63041) && (cfg == nil || v.N("round") > cfg.N("round") || v.N("round") == cfg.N("round") && v.N("tid") < cfg.N("tid")) {
			cfg = v
		}
	}
	if cfg == nil || e.warEventOpeningTime(r, cfg.N("open_time")) > e.Sec() {
		return nil, Deny("leader unavailable")
	}
	city := Get(r, 21041)
	path := []int64{}
	for _, v := range args.A("pathList") {
		path = append(path, gameconfig.Number(v))
	}
	if _, err := e.warMassPath(r, city, path); err != nil {
		return nil, err
	}
	travel := int64(len(path)) * e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
	fight := e.Config.Constants.N("WAR_GRAB_FIGHT_TIME")
	if travel <= 0 || fight <= 0 {
		return nil, Deny("leader duration missing")
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return nil, err
	}
	npc := cfg.N("soldier_npc")
	if Get(r, 62041) > 0 {
		npc = cfg.N("mess_soldier_npc")
	}
	enemy, err := e.siegeNPCArmy(r, npc)
	if err != nil {
		return nil, err
	}
	npcCfg := e.Config.Get("WarSoldierNpc", npc)
	if npcCfg == nil || len(npcCfg.A("soldier_tid_list")) == 0 {
		return nil, Deny("leader NPC missing")
	}
	all, err := readPrivate[map[int64]*WarFieldArmy](r, "war:field-armies")
	if err != nil {
		return nil, err
	}
	if all == nil {
		all = map[int64]*WarFieldArmy{}
	}
	for _, a := range all {
		if a.Type == 2 && a.State != 0 {
			return nil, Deny("leader fight already active")
		}
	}
	typ := e.Config.Get("GrabEventType", 2)
	if typ == nil {
		return nil, Deny("leader cost missing")
	}
	if err = Spend(r, e.Config.Constants.N("WAR_GRAB_ITEM"), typ.N("cost_count")); err != nil {
		return nil, err
	}
	all[kind] = &WarFieldArmy{Type: 2, RewardItems: []int64{}, RewardCounts: []int64{}, Event: cfg.N("tid"), WarPersonalArmy: WarPersonalArmy{Kind: kind, Slot: Get(r, 24043), UnionID: Get(r, 1052), Round: Get(r, 63041), City: city, Start: e.Sec(), Arrival: e.Sec() + travel, End: e.Sec() + travel + fight, ReturnEnd: e.Sec() + 2*travel + fight, State: 1, Path: path, Stats: stats, Enemy: enemy, EnemyTid: gameconfig.Number(npcCfg.A("soldier_tid_list")[0])}}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	delete(moves, kind)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, err
	}
	r.Set(Key(89041, kind), 1)
	return true, writePrivate(r, "war:field-armies", all)
}
