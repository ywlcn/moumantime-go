package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const FeastActivityID int64 = 854

type feastCell struct {
	Slot      int64           `json:"slotId" msgpack:"slotId"`
	Crop      int64           `json:"cropId" msgpack:"cropId"`
	Start     int64           `json:"startTime" msgpack:"startTime"`
	End       int64           `json:"finishTime" msgpack:"finishTime"`
	Assisted  int64           `json:"assistedCount" msgpack:"assistedCount"`
	CanAssist bool            `json:"canAssist" msgpack:"canAssist"`
	Helpers   map[int64]int64 `json:"-" msgpack:"-"`
}

// Private cells preserve cooldowns separately from the client view.
type feastCrop struct {
	Cell    feastCell
	Helpers map[int64]int64
}
type feastOrder struct {
	Slot    int64 `json:"slotId" msgpack:"slotId"`
	Item    int64 `json:"needItem" msgpack:"needItem"`
	NPC     int64 `json:"npc" msgpack:"npc"`
	Quality int64 `json:"quality" msgpack:"quality"`
	Level   int64 `json:"lv" msgpack:"lv"`
}
type feastMember struct {
	Account                                                                                                             string
	ID, Server, Union, Level, Exp, Score, Day, Joins, Assists, Assisted, OrderCount, Refresh, AutoEnd, AutoStart, Title int64
	Crops                                                                                                               map[int64]*feastCrop
	Settings, Unlock, Cooked, Hosted, Planted, Matured, Harvested                                                       map[int64]int64
	Orders                                                                                                              []*feastOrder
	AutoAward                                                                                                           map[int64]int64
}
type feastBanquet struct {
	ID, Owner, Open, Start, End int64
	Guests                      []int64
	Reported                    bool
}
type feastWorld struct {
	Period, Serial int64
	Members        map[int64]*feastMember
	Banquets       map[int64]*feastBanquet
}

func FeastWorldAccount(server int64) string { return fmt.Sprintf("\x00system/feast/%d", server) }
func FeastWorldInitial(account string) *storage.Role {
	return &storage.Role{ID: 9000000000854, Account: account, Attributes: map[string]any{}}
}
func (e *Engine) feastWorld(w *storage.Role) (*feastWorld, error) {
	s, err := readPrivate[*feastWorld](w, "feast:v1")
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	if s == nil || s.Period != p {
		s = &feastWorld{Period: p, Members: map[int64]*feastMember{}, Banquets: map[int64]*feastBanquet{}}
	}
	return s, nil
}
func (e *Engine) FeastPeers(w *storage.Role) (map[int64]string, error) {
	s, err := e.feastWorld(w)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for id, m := range s.Members {
		out[id] = m.Account
	}
	return out, nil
}
func (e *Engine) feastYield(m *feastMember) map[int64]int64 {
	out := map[int64]int64{}
	for lv := int64(1); lv <= m.Level; lv++ {
		row := e.Config.Get("FeastLv", lv)
		for _, pair := range [][2]string{{"unlock_items", "item_count"}, {"unlock_items2", "item_count2"}} {
			for _, v := range row.A(pair[0]) {
				out[gameconfig.Number(v)] += row.N(pair[1])
			}
		}
	}
	return out
}
func (e *Engine) feastDay(m *feastMember) {
	day := (e.Sec() + 28800) / 86400
	if day != m.Day {
		m.Day = day
		m.Joins = 0
		m.Assists = 0
		m.Assisted = 0
	}
}
func (e *Engine) feastProject(r *storage.Role, m *feastMember) error {
	for id, n := range map[int64]int64{1316: 854, 2316: m.Joins, 3316: m.Assists, 5316: m.Level, 9316: m.Exp, 10316: m.Score, 11316: m.AutoEnd, 13316: m.Title, 14316: m.OrderCount} {
		r.Set(id, n)
	}
	for base, values := range map[int64]map[int64]int64{4316: e.feastYield(m), 8316: m.Cooked, 12316: m.Hosted, 17316: m.Unlock, 18316: m.Planted, 19316: m.Matured, 20316: m.Harvested} {
		for k, v := range values {
			if base == 17316 {
				r.Set(Key(base, k), v != 0)
			} else {
				r.Set(Key(base, k), v)
			}
		}
	}
	p, err := e.activityProgress(r, 854)
	if err != nil {
		return err
	}
	p.Joined = true
	p.Union = m.Union
	p.UnionName, _ = r.Attributes["2052"].(string)
	p.UnionJob = Get(r, 1051)
	p.Score = m.Score
	p.Progress[1] = m.Level
	p.Progress[2] = m.Level
	p.Progress[3] = m.OrderCount
	p.Progress[4] = m.OrderCount
	return writePrivate(r, "activity:854", p)
}
func (e *Engine) FeastProject(r *storage.Role) error {
	p, _, _ := e.activityPeriod()
	old, err := readPrivate[int64](r, "feast-project-period")
	if err != nil {
		return err
	}
	if old == p {
		return nil
	}
	for _, id := range []int64{1316, 2316, 3316, 5316, 6316, 9316, 10316, 11316, 13316, 14316, 15316, 21316, 22316} {
		r.Set(id, 0)
	}
	for _, tb := range []struct {
		name string
		base int64
	}{{"FeastCrop", 4316}, {"FeastDish", 8316}, {"FeastOpen", 12316}, {"FeastAreaSlot", 17316}, {"FeastCrop", 18316}, {"FeastCrop", 19316}, {"FeastCrop", 20316}, {"FeastLv", 23316}, {"FeastOpen", 25316}, {"FeastOpen", 26316}} {
		for id := range e.Config.Index[tb.name] {
			if tb.base == 17316 || tb.base == 23316 || tb.base == 25316 || tb.base == 26316 {
				r.Set(Key(tb.base, id), false)
			} else {
				r.Set(Key(tb.base, id), 0)
			}
		}
	}
	for q := int64(2); q <= 6; q++ {
		r.Set(Key(24316, q), false)
	}
	return writePrivate(r, "feast-project-period", p)
}
func (e *Engine) feastGain(r *storage.Role, m *feastMember, a *Award, exp, score int64) error {
	if exp > 0 {
		if err := e.Grant(r, a, 172401, exp); err != nil {
			return err
		}
		m.Exp += exp
	}
	if score > 0 {
		for _, id := range []int64{172402, 172403} {
			if err := e.Grant(r, a, id, score); err != nil {
				return err
			}
		}
		m.Score += score
	}
	return nil
}

// The native client consumes 26200705 level notifications; its levelUp wrapper
// has no caller. Advance from earned cumulative experience, including old saves
// which accumulated experience before automatic advancement was implemented.
// Unlock yields are derived by feastProject; this never grants experience/items.
func (e *Engine) feastAdvanceLevel(m *feastMember) (bool, error) {
	before := m.Level
	for {
		row := e.Config.Get("FeastLv", m.Level+1)
		if row == nil || m.Exp < row.N("need_exp") {
			break
		}
		if row.N("need_exp") <= e.Config.Get("FeastLv", m.Level).N("need_exp") {
			return false, fmt.Errorf("invalid feast level threshold")
		}
		m.Level++
	}
	if before == m.Level {
		return false, nil
	}
	return true, e.feastOrders(m, true)
}
func feastIDs[T any](m map[int64]T) []int64 {
	a := []int64{}
	for id := range m {
		a = append(a, id)
	}
	sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
	return a
}
func (e *Engine) feastCells(m, viewer *feastMember) []feastCell {
	out := []feastCell{}
	for _, id := range feastIDs(m.Crops) {
		c := m.Crops[id]
		v := c.Cell
		v.CanAssist = viewer.ID != m.ID && e.Sec()*1000 < v.End && v.Assisted < e.Config.Get("FeastCrop", v.Crop).N("assist_count") && e.Sec()-c.Helpers[viewer.ID] >= 3600 && m.Assisted < 20 && viewer.Assists < 20
		out = append(out, v)
	}
	return out
}
func (e *Engine) feastFarm(m, viewer *feastMember) any {
	return map[string]any{"playerId": m.ID, "level": m.Level, "cellDataList": e.feastCells(m, viewer), "unlockSlotIdList": feastIDs(m.Unlock), "unionId": m.Union}
}
func (e *Engine) feastHarvest(r *storage.Role, m *feastMember, a *Award, slot int64, automatic bool) error {
	c := m.Crops[slot]
	if c == nil || c.Cell.End > e.Sec()*1000 {
		return Deny("crop is not mature")
	}
	cfg := e.Config.Get("FeastCrop", c.Cell.Crop)
	n := e.feastYield(m)[c.Cell.Crop] * cfg.N("reward_count")
	if n <= 0 {
		return Deny("crop yield unavailable")
	}
	if err := e.Grant(r, a, cfg.N("reward"), n); err != nil {
		return err
	}
	if err := e.feastGain(r, m, a, cfg.N("exp"), 0); err != nil {
		return err
	}
	m.Matured[c.Cell.Crop]++
	m.Harvested[c.Cell.Crop] += n
	if automatic {
		m.AutoAward[cfg.N("reward")] += n
		m.AutoAward[172401] += cfg.N("exp")
	}
	delete(m.Crops, slot)
	return nil
}
func (e *Engine) feastPlant(m *feastMember, slot, crop, now int64) error {
	row := e.Config.Get("FeastCrop", crop)
	area := e.Config.Get("FeastAreaSlot", slot)
	if row == nil || m.Unlock[slot] == 0 || row.N("area") != area.N("area") || e.feastYield(m)[crop] <= 0 || m.Crops[slot] != nil {
		return Deny("crop or plot unavailable")
	}
	m.Crops[slot] = &feastCrop{Cell: feastCell{Slot: slot, Crop: crop, Start: now, End: now + row.N("need_time")*1000}, Helpers: map[int64]int64{}}
	m.Planted[crop]++
	return nil
}
func (e *Engine) feastAuto(r *storage.Role, m *feastMember, a *Award) error {
	if m.AutoEnd == 0 {
		return nil
	}
	until := e.Sec() * 1000
	if until > m.AutoEnd {
		until = m.AutoEnd
	}
	for _, slot := range feastIDs(m.Settings) {
		crop := m.Settings[slot]
		if crop == 0 {
			continue
		}
		for loops := 0; loops < 40; loops++ {
			c := m.Crops[slot]
			if c == nil {
				break
			}
			if c.Cell.End > until {
				break
			}
			end := c.Cell.End
			if err := e.feastHarvest(r, m, a, slot, true); err != nil {
				return err
			}
			if end < m.AutoEnd {
				if err := e.feastPlant(m, slot, crop, end); err != nil {
					return err
				}
			} else {
				break
			}
		}
	}
	return nil
}
func (e *Engine) feastCook(r *storage.Role, m *feastMember, a *Award, dish, count int64) error {
	cfg := e.Config.Get("FeastDish", dish)
	if cfg == nil || count < 1 || count > 100 {
		return Deny("invalid dish count")
	}
	ids, counts := cfg.A("need_items"), cfg.A("need_items_counts")
	if len(ids) != len(counts) {
		return fmt.Errorf("invalid feast recipe")
	}
	for i, v := range ids {
		if err := Spend(r, gameconfig.Number(v), gameconfig.Number(counts[i])*count); err != nil {
			return err
		}
	}
	if err := e.Grant(r, a, dish, count); err != nil {
		return err
	}
	m.Cooked[dish] += count
	return e.feastGain(r, m, a, cfg.N("exp")*count, 0)
}
func (e *Engine) feastOrders(m *feastMember, force bool) error {
	sec := e.Sec() + 28800
	day := sec / 86400
	hour := sec % 86400 / 3600
	epoch := day * 2
	if hour >= 18 {
		epoch += 2
	} else if hour >= 10 {
		epoch++
	}
	if !force && epoch == m.Refresh {
		return nil
	}
	m.Refresh = epoch
	row := e.Config.Get("FeastLv", m.Level)
	pools := []string{"blue_pool", "purple_pool", "orange_pool"}
	weights := []int64{}
	for _, v := range row.A("pool_weight") {
		weights = append(weights, gameconfig.Number(v))
	}
	if len(weights) == 0 {
		return fmt.Errorf("missing feast order weights")
	}
	m.Orders = []*feastOrder{}
	for slot := int64(1); slot <= 3; slot++ {
		ix, err := bookRoll(weights)
		if err != nil {
			return err
		}
		if ix >= len(pools) {
			return fmt.Errorf("invalid feast order pool")
		}
		pool := row.A(pools[ix])
		available := []any{}
		for _, dish := range pool {
			valid := true
			for _, ingredient := range e.Config.Get("FeastDish", gameconfig.Number(dish)).A("need_items") {
				if e.feastYield(m)[gameconfig.Number(ingredient)] == 0 {
					valid = false
				}
			}
			if valid {
				available = append(available, dish)
			}
		}
		pool = available
		if len(pool) == 0 {
			return nil
		}
		ww := make([]int64, len(pool))
		for i := range ww {
			ww[i] = 1
		}
		pick, err := bookRoll(ww)
		if err != nil {
			return err
		}
		m.Orders = append(m.Orders, &feastOrder{Slot: slot, Item: gameconfig.Number(pool[pick]), NPC: 102001, Quality: int64(ix + 3), Level: m.Level})
	}
	return nil
}

// Caller must atomically lock world, actor, and every affected peer role. A
// failed command discards all private ledgers, item writes and receipt changes.
func (e *Engine) Feast(w, r *storage.Role, peers map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if _, err := e.genericDefinition(r, 854); err != nil {
		return nil, err
	}
	if err := e.FeastProject(r); err != nil {
		return nil, err
	}
	s, err := e.feastWorld(w)
	if err != nil {
		return nil, err
	}
	m := s.Members[r.ID]
	award := NewAward()
	if m == nil {
		if op != "enter" {
			return nil, Deny("enter feast first")
		}
		if len(s.Members) >= 1000 {
			return nil, Deny("feast capacity reached")
		}
		m = &feastMember{Account: r.Account, ID: r.ID, Server: Get(r, 1061), Level: 1, Crops: map[int64]*feastCrop{}, Settings: map[int64]int64{}, Unlock: map[int64]int64{101: 1, 102: 1}, Cooked: map[int64]int64{}, Hosted: map[int64]int64{}, Planted: map[int64]int64{}, Matured: map[int64]int64{}, Harvested: map[int64]int64{}, AutoAward: map[int64]int64{}}
		s.Members[r.ID] = m
		if err := e.Grant(r, award, 172405, 1); err != nil {
			return nil, err
		}
	}
	if m.Account != r.Account || m.Server != Get(r, 1061) {
		return nil, Deny("feast identity changed")
	}
	m.Union = Get(r, 1052)
	e.feastDay(m)
	read := op == "enter" || op == "visitArea" || op == "assistList" || op == "getSettings" || op == "visitBanquet" || op == "banquetList" || op == "reportBanquet" || op == "getTypeTitle" || op == "endAuto"
	if !read && !e.activityOpen() {
		return nil, Deny("feast has settled")
	}
	if err := e.feastAuto(r, m, award); err != nil {
		return nil, err
	}
	if op != "levelUp" {
		if _, err := e.feastAdvanceLevel(m); err != nil {
			return nil, err
		}
	}
	if e.activityOpen() {
		if err := e.feastOrders(m, false); err != nil {
			return nil, err
		}
	}
	out := any(map[string]any{})
	slots := args.A("slotIdList")
	distinct := map[int64]bool{}
	for _, v := range slots {
		id := gameconfig.Number(v)
		if id <= 0 || distinct[id] {
			return nil, Deny("duplicate or invalid plot")
		}
		distinct[id] = true
	}
	if len(slots) > 18 {
		return nil, Deny("too many plots")
	}
	switch op {
	case "enter":
		out = map[string]any{"orderDataList": m.Orders, "cellDataList": e.feastCells(m, m), "unionId": m.Union, "banquetInfoList": e.feastEnded(s, m)}
	case "levelUp":
		row := e.Config.Get("FeastLv", m.Level+1)
		if row == nil || m.Exp < row.N("need_exp") {
			return nil, Deny("feast experience insufficient")
		}
		m.Level++
		if err := e.feastOrders(m, true); err != nil {
			return nil, err
		}
		out = map[string]any{"level": m.Level}
	case "unlockAreaSlot":
		id := args.N("slotId")
		row := e.Config.Get("FeastAreaSlot", id)
		if row == nil || m.Unlock[id] > 0 || m.Level < row.N("unlock_lv") {
			return nil, Deny("plot locked or already built")
		}
		m.Unlock[id] = 1
	case "plant":
		crops := args.A("cropIdList")
		if len(slots) == 0 || len(slots) != len(crops) || m.AutoEnd > e.Sec()*1000 {
			return nil, Deny("invalid planting request")
		}
		starts, ends := []int64{}, []int64{}
		for i, v := range slots {
			id := gameconfig.Number(v)
			if err := e.feastPlant(m, id, gameconfig.Number(crops[i]), e.Sec()*1000); err != nil {
				return nil, err
			}
			starts = append(starts, m.Crops[id].Cell.Start)
			ends = append(ends, m.Crops[id].Cell.End)
		}
		out = map[string]any{"startTimeList": starts, "finishTimeList": ends}
	case "harvest", "clear", "speedUp":
		if len(slots) == 0 || m.AutoEnd > e.Sec()*1000 {
			return nil, Deny("manual harvest unavailable")
		}
		counts := args.A("countList")
		if op == "speedUp" && len(counts) != len(slots) {
			return nil, Deny("speed count mismatch")
		}
		ends := []int64{}
		for i, v := range slots {
			id := gameconfig.Number(v)
			c := m.Crops[id]
			if c == nil {
				return nil, Deny("empty plot")
			}
			switch op {
			case "harvest":
				if err := e.feastHarvest(r, m, award, id, false); err != nil {
					return nil, err
				}
			case "clear":
				delete(m.Crops, id)
			case "speedUp":
				n := gameconfig.Number(counts[i])
				remain := (c.Cell.End - e.Sec()*1000 + 1199999) / 1200000
				if n < 1 || n > remain {
					return nil, Deny("invalid speed count")
				}
				if err := Spend(r, 172405, n); err != nil {
					return nil, err
				}
				c.Cell.End -= n * 1200000
				if c.Cell.End < e.Sec()*1000 {
					c.Cell.End = e.Sec() * 1000
				}
				ends = append(ends, c.Cell.End)
			}
		}
		out = map[string]any{"finishTimeList": ends, "awardData": award}
	case "cook":
		if err := e.feastCook(r, m, award, args.N("dishId"), args.N("count")); err != nil {
			return nil, err
		}
		out = map[string]any{"awardData": award}
	case "submitOrder", "cancelOrder":
		var order *feastOrder
		for _, o := range m.Orders {
			if o.Slot == args.N("slotId") {
				order = o
			}
		}
		if order == nil || order.Item == 0 {
			return nil, Deny("order unavailable")
		}
		exp, score := int64(0), int64(0)
		if op == "submitOrder" {
			if args.N("needItem") != order.Item {
				return nil, Deny("order changed")
			}
			if err := Spend(r, order.Item, 1); err != nil {
				return nil, err
			}
			quality := e.Config.Get("FeastDishQuality", order.Quality)
			exp, score = quality.N("exp"), quality.N("score")
			if err := e.feastGain(r, m, award, exp, score); err != nil {
				return nil, err
			}
			m.OrderCount++
		}
		order.Item = 0
		order.NPC = 0
		order.Quality = 0
		order.Level = 0
		out = map[string]any{"orderDataList": m.Orders, "exp": exp, "score": score}
	case "getSettings", "saveSettings":
		if op == "saveSettings" {
			crops := args.A("cropIdList")
			if len(slots) == 0 || len(crops) != len(slots) || m.AutoEnd > e.Sec()*1000 {
				return nil, Deny("settings unavailable")
			}
			for i, v := range slots {
				id, crop := gameconfig.Number(v), gameconfig.Number(crops[i])
				if m.Unlock[id] == 0 || crop != 0 && (e.feastYield(m)[crop] == 0 || e.Config.Get("FeastCrop", crop).N("area") != e.Config.Get("FeastAreaSlot", id).N("area")) {
					return nil, Deny("invalid automatic plot")
				}
				m.Settings[id] = crop
			}
		}
		ids, cs := []int64{}, []int64{}
		for _, id := range feastIDs(m.Settings) {
			ids = append(ids, id)
			cs = append(cs, m.Settings[id])
		}
		out = map[string]any{"slotIdList": ids, "cropIdList": cs}
	case "startAuto":
		p, err := e.activityProgress(r, 854)
		if err != nil {
			return nil, err
		}
		if m.Level < 3 || (!p.Tiers[1] && !p.Tiers[2]) || m.AutoEnd > e.Sec()*1000 {
			return nil, Deny("automatic farming locked")
		}
		n := 0
		for _, crop := range m.Settings {
			if crop > 0 {
				n++
			}
		}
		if n == 0 {
			return nil, Deny("no automatic crop selected")
		}
		m.AutoStart = e.Sec() * 1000
		m.AutoEnd = m.AutoStart + 43200000
		_, close, _ := e.activityPeriod()
		if m.AutoEnd > close*1000 {
			m.AutoEnd = close * 1000
		}
		m.AutoAward = map[int64]int64{}
		for _, id := range feastIDs(m.Settings) {
			if m.Settings[id] > 0 && m.Crops[id] == nil {
				if err := e.feastPlant(m, id, m.Settings[id], m.AutoStart); err != nil {
					return nil, err
				}
			}
		}
		out = map[string]any{"cellDataList": e.feastCells(m, m)}
	case "endAuto":
		if m.AutoEnd == 0 {
			return nil, Deny("automatic farming not started")
		}
		gains := NewAward()
		for _, id := range feastIDs(m.AutoAward) {
			gains.IDs = append(gains.IDs, Key(13005, id))
			gains.Counts = append(gains.Counts, m.AutoAward[id])
		}
		duration := e.Sec()*1000 - m.AutoStart
		if duration > m.AutoEnd-m.AutoStart {
			duration = m.AutoEnd - m.AutoStart
		}
		m.AutoEnd = 0
		out = map[string]any{"cellDataList": e.feastCells(m, m), "awardData": gains, "duration": duration, "harvestCount": m.AutoAward[172401] / 10, "assistedCount": m.Assisted, "exp": m.AutoAward[172401]}
	case "visitArea", "assist":
		target := s.Members[args.N("targetPlayerId")]
		if target == nil || target.Server != m.Server {
			return nil, Deny("farmer unavailable")
		}
		e.feastDay(target)
		if op == "assist" {
			if target.ID == m.ID || len(slots) == 0 || m.Assists+int64(len(slots)) > 20 || target.Assisted+int64(len(slots)) > 20 {
				return nil, Deny("assistance unavailable")
			}
			for _, v := range slots {
				c := target.Crops[gameconfig.Number(v)]
				if c == nil || c.Cell.End <= e.Sec()*1000 || c.Cell.Assisted >= e.Config.Get("FeastCrop", c.Cell.Crop).N("assist_count") || e.Sec()-c.Helpers[m.ID] < 3600 {
					return nil, Deny("plot cannot be assisted")
				}
				if c.Helpers == nil {
					c.Helpers = map[int64]int64{}
				}
				c.Helpers[m.ID] = e.Sec()
				c.Cell.End -= e.Config.Get("FeastCrop", c.Cell.Crop).N("assist_time") * 1000
				if c.Cell.End < e.Sec()*1000 {
					c.Cell.End = e.Sec() * 1000
				}
				c.Cell.Assisted++
				m.Assists++
				target.Assisted++
				if err := e.Grant(r, award, e.Config.Get("FeastCrop", c.Cell.Crop).N("reward"), 1); err != nil {
					return nil, err
				}
			}
		}
		out = e.feastFarm(target, m)
	case "assistList":
		list := []any{}
		for _, id := range feastIDs(s.Members) {
			v := s.Members[id]
			e.feastDay(v)
			n := 0
			for _, c := range e.feastCells(v, m) {
				if c.CanAssist {
					n++
				}
			}
			list = append(list, map[string]any{"playerId": id, "level": v.Level, "toAssistCount": n})
		}
		out = map[string]any{"playerInfoList": list}
	default:
		out, err = e.feastDinner(s, m, r, peers, op, args, award)
		if err != nil {
			return nil, err
		}
	}
	if advanced, err := e.feastAdvanceLevel(m); err != nil {
		return nil, err
	} else if advanced {
		if result, ok := out.(map[string]any); ok {
			if op == "levelUp" {
				result["level"] = m.Level
			}
			if _, exists := result["orderDataList"]; exists {
				result["orderDataList"] = m.Orders
			}
		}
	}
	if err := e.feastProject(r, m); err != nil {
		return nil, err
	}
	for _, peer := range peers {
		if peer.Account != r.Account {
			if pm := s.Members[peer.ID]; pm != nil {
				if err := e.feastProject(peer, pm); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := writePrivate(w, "feast:v1", s); err != nil {
		return nil, err
	}
	return out, nil
}
