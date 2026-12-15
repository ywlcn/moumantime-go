package gameplay

import (
	"encoding/json"
	"fmt"
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Public resources and their marching/collecting troops have one durable world owner.
type WarPublicNode struct {
	ID           int64  `json:"id" msgpack:"id"`
	Event        int64  `json:"eventTid" msgpack:"eventTid"`
	City         int64  `json:"cityTid" msgpack:"cityTid"`
	Tile         int64  `json:"tileTid" msgpack:"tileTid"`
	Resource     int64  `json:"res" msgpack:"res"`
	Total        int64  `json:"count" msgpack:"count"`
	Left         int64  `json:"leftCnt" msgpack:"leftCnt"`
	RoleID       int64  `json:"roleId" msgpack:"roleId"`
	Start        int64  `json:"startTime" msgpack:"startTime"`
	End          int64  `json:"endTime" msgpack:"endTime"`
	Manual       bool   `json:"manualRefresh" msgpack:"manualRefresh"`
	Army         string `json:"army" msgpack:"-"`
	BeatID       int64  `json:"beatId" msgpack:"-"`
	BeatSequence int64  `json:"beatSequence" msgpack:"-"`
}
type WarPublicArmy struct {
	Account                                                                                                  string
	RoleID, UnionID, Round, Kind, Node, Home, City, Start, Arrival, End, ReturnEnd, State, Collected, Travel int64
	Stats                                                                                                    WarSoldierStats
	CollectBonus                                                                                             int64
	Speed                                                                                                    float64
	Path                                                                                                     []int64
}
type WarPublicWorld struct {
	Round   int64
	Nodes   map[int64]*WarPublicNode
	Armies  map[string]*WarPublicArmy
	Notices map[string][]any
}

func readWarPublic(shared *storage.Role) (WarPublicWorld, error) {
	w, err := readPrivate[WarPublicWorld](shared, "war:public-collect:v1")
	if w.Nodes == nil {
		w.Nodes = map[int64]*WarPublicNode{}
	}
	if w.Armies == nil {
		w.Armies = map[string]*WarPublicArmy{}
	}
	if w.Notices == nil {
		w.Notices = map[string][]any{}
	}
	return w, err
}
func WarPublicCollectState(shared *storage.Role) (map[int64]string, error) {
	w, err := readWarPublic(shared)
	out := map[int64]string{}
	for id, n := range w.Nodes {
		b, er := json.Marshal(n)
		if er != nil {
			return nil, er
		}
		out[id] = string(b)
	}
	return out, err
}
func WarPublicCollectChanges(shared *storage.Role, before map[int64]string) ([]int64, error) {
	after, err := WarPublicCollectState(shared)
	ids := []int64{}
	for id, s := range after {
		if before[id] != s {
			ids = append(ids, id)
		}
		delete(before, id)
	}
	for id := range before {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, err
}
func WarPublicCollectParticipants(shared *storage.Role) []string {
	w, err := readWarPublic(shared)
	if err != nil {
		return nil
	}
	set := map[string]bool{}
	for _, a := range w.Armies {
		if a.State != 0 {
			set[a.Account] = true
		}
	}
	out := []string{}
	for acc := range set {
		out = append(out, acc)
	}
	return out
}
func WarPublicCollectView(shared, r *storage.Role) []*WarPublicNode {
	w, err := readWarPublic(shared)
	out := []*WarPublicNode{}
	if err != nil || w.Round != Get(r, 63041) {
		return out
	}
	for _, n := range w.Nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (e *Engine) warPublicSeed(w *WarPublicWorld, r *storage.Role) error {
	var cfg gameconfig.Row
	for _, v := range e.Config.Tables["GrabCollectEvent"] {
		if v.N("lv") == 1 && v.N("round") <= w.Round && (cfg == nil || v.N("round") > cfg.N("round") || v.N("round") == cfg.N("round") && v.N("tid") < cfg.N("tid")) {
			cfg = v
		}
	}
	if cfg == nil || len(cfg.A("res")) == 0 || len(cfg.A("res")) != len(cfg.A("res_count")) {
		return Deny("public collect configuration missing")
	}
	if e.warEventOpeningTime(r, cfg.N("open_time")) > e.Sec() {
		return nil
	}
	cap := e.Config.Constants.N("WAR_GRAB_PVP_REFRESH_COUNT")
	if cap < 1 || cap > 10 {
		return Deny("public collect count missing")
	}
	for _, city := range e.Config.Tables["WarCity"] {
		if city.N("map") != Get(r, 71041) {
			continue
		}
		for i, raw := range city.A("collect_pos") {
			if int64(i) >= cap {
				break
			}
			tile := gameconfig.Number(raw)
			if e.Config.Get("WarTilePos", tile) == nil {
				return Deny("public collect tile missing")
			}
			id := w.Round*10000000 + city.N("tid")*100 + int64(i) + 1
			if w.Nodes[id] != nil {
				continue
			}
			j := i % len(cfg.A("res"))
			cnt := gameconfig.Number(cfg.A("res_count")[j])
			if cnt <= 0 {
				return Deny("invalid resource capacity")
			}
			w.Nodes[id] = &WarPublicNode{ID: id, Event: cfg.N("tid"), City: city.N("tid"), Tile: tile, Resource: gameconfig.Number(cfg.A("res")[j]), Total: cnt, Left: cnt}
		}
	}
	return nil
}
func warPublicKey(r *storage.Role, kind int64) string { return fmt.Sprintf("%s:%d", r.Account, kind) }
func warPublicTeam(a *WarPublicArmy) map[string]any {
	begin, end, start, target := a.Start, a.Arrival, a.Home, a.City
	path := append([]int64{}, a.Path...)
	if a.State == 9 {
		begin, end = a.Arrival, a.End
	}
	if a.State == 0 {
		begin, end, start, target = 0, 0, a.Home, a.Home
		path = []int64{}
	}
	if a.State == 2 {
		begin, end, start, target = a.End, a.ReturnEnd, a.City, a.Home
		for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
			path[i], path[j] = path[j], path[i]
		}
	}
	return map[string]any{"soldier": a.Stats.Soldier, "soldierPower": a.Stats.Power, "roleId": a.RoleID, "unionId": a.UnionID, "soldierType": a.Kind, "soldierCount": a.Stats.Count, "state": a.State, "targetType": int64(4), "targetParam": a.Node, "start": start, "target": target, "startTime": begin, "endTime": end, "pathList": path, "food": int64(0)}
}
func WarPublicCollectTeams(shared, r *storage.Role) []any {
	w, err := readWarPublic(shared)
	out := []any{}
	if err != nil {
		return out
	}
	for _, a := range w.Armies {
		if a.Account == r.Account && Get(r, Key(89041, a.Kind)) == a.State && a.Round == Get(r, 63041) && a.UnionID == Get(r, 1052) {
			view := warPublicTeam(a)
			view["soldierCount"] = Get(r, Key(90041, a.Kind))
			out = append(out, view)
		}
	}
	return out
}
func WarPublicCollectInfo(shared, r *storage.Role, id int64) (any, error) {
	w, err := readWarPublic(shared)
	if err != nil {
		return nil, err
	}
	n := w.Nodes[id]
	if n == nil || w.Round != Get(r, 63041) || n.Left <= 0 {
		return nil, Deny("collection unavailable")
	}
	var team any
	if a := w.Armies[n.Army]; a != nil && a.State != 0 {
		v := warPublicTeam(a)
		v["endTime"] = a.Arrival
		team = v
	}
	beatID := int64(0)
	if n.BeatSequence > 0 {
		beatID = n.BeatID
	}
	return map[string]any{"occupyTeam": team, "beatId": beatID}, nil
}
func (e *Engine) warPublicFinish(w *WarPublicWorld, a *WarPublicArmy, n *WarPublicNode, r *storage.Role, at int64, beat int64) error {
	amount := int64(0)
	if a.State == 9 {
		amount = min(n.Left, int64(math.Floor(float64(max(int64(0), min(at, a.End)-a.Arrival))*a.Speed)))
	}
	n.Left -= amount
	amount += a.Collected
	if amount > 0 || beat != 0 {
		award := NewAward()
		if err := e.Grant(r, award, n.Resource, amount); err != nil {
			return err
		}
		if err := appendWarEventReceipt(r, WarEventReceipt{Event: n.Event, Type: 4, Win: beat == 0, Award: award, BeatPlayerID: beat, Time: max(int64(0), at-a.Start-a.Travel)}); err != nil {
			return err
		}
	}
	a.Collected = amount
	a.End = at
	a.ReturnEnd = at + max(int64(1), a.Travel)
	a.State = 2
	r.Set(Key(89041, a.Kind), 2)
	if n.Army == warPublicKey(r, a.Kind) {
		n.Army = ""
		n.RoleID = 0
		n.Start = at
		n.End = 0
		n.BeatID = 0
		if beat != 0 {
			if n.BeatSequence >= 9007199254740991 {
				return Deny("collect displacement sequence exhausted")
			}
			n.BeatID = r.ID
			n.BeatSequence++
		}
		if n.Left == 0 {
			n.End = at
		}
	}
	return nil
}
func (e *Engine) WarPublicCollectSync(shared, actor *storage.Role, roles map[string]*storage.Role) error {
	w, err := readWarPublic(shared)
	if err != nil {
		return err
	}
	round := Get(actor, 63041)
	if w.Round > round {
		return Deny("stale collect round")
	}
	// A former guild member remains in the transaction until its marching army returns.
	for _, a := range w.Armies {
		if a.State != 0 && roles[a.Account] == nil {
			return ErrUnionParticipants
		}
	}
	if w.Round < round {
		for _, a := range w.Armies {
			if a.State != 0 {
				r := roles[a.Account]
				if Get(r, Key(89041, a.Kind)) == a.State {
					r.Set(Key(89041, a.Kind), 0)
				}
			}
		}
		w = WarPublicWorld{Round: round, Nodes: map[int64]*WarPublicNode{}, Armies: map[string]*WarPublicArmy{}, Notices: map[string][]any{}}
	}
	if err = e.warPublicSeed(&w, actor); err != nil {
		return err
	}
	for _, a := range w.Armies {
		if a.State == 0 {
			continue
		}
		r := roles[a.Account]
		if a.UnionID != Get(r, 1052) || a.Round != Get(r, 63041) {
			if n := w.Nodes[a.Node]; n != nil && n.Army == warPublicKey(r, a.Kind) {
				n.Army = ""
				n.RoleID = 0
				n.Start = e.Sec()
				n.End = 0
			}
			if Get(r, Key(89041, a.Kind)) == a.State {
				r.Set(Key(89041, a.Kind), 0)
			}
			a.State = 0
		}
	}
	// Process actual arrivals, depletion and returns in chronological order.
	for {
		var a *WarPublicArmy
		key := ""
		at := int64(0)
		for k, v := range w.Armies {
			t := int64(0)
			switch v.State {
			case 1:
				t = v.Arrival
			case 9:
				t = v.End
			case 2:
				t = v.ReturnEnd
			}
			if t > 0 && t <= e.Sec() && (a == nil || t < at || t == at && k < key) {
				a, key, at = v, k, t
			}
		}
		if a == nil {
			break
		}
		r := roles[a.Account]
		n := w.Nodes[a.Node]
		if n == nil {
			return Deny("collect target missing")
		}
		if a.State == 2 {
			a.State = 0
			r.Set(Key(89041, a.Kind), 0)
			continue
		}
		if a.State == 9 {
			if err = e.warPublicFinish(&w, a, n, r, at, 0); err != nil {
				return err
			}
			continue
		}
		if n.Left <= 0 {
			if err = e.warPublicFinish(&w, a, n, r, at, 0); err != nil {
				return err
			}
			continue
		}
		defender := w.Armies[n.Army]
		if defender != nil && defender != a && defender.State == 9 {
			if defender.UnionID == a.UnionID {
				if err = e.warPublicFinish(&w, a, n, r, at, 0); err != nil {
					return err
				}
				continue
			}
			enemy := roles[defender.Account]
			if defender.State == 9 {
				delta := min(n.Left, int64(math.Floor(float64(max(int64(0), at-defender.Arrival))*defender.Speed)))
				defender.Collected += delta
				n.Left -= delta
				defender.Arrival = at
				n.Start = at
			}
			ownType, otherType := e.Config.Get("SoldierType", a.Kind), e.Config.Get("SoldierType", defender.Kind)
			if ownType == nil || otherType == nil {
				return Deny("collect battle type missing")
			}
			own := []battle.Army{{Type: a.Kind, Count: a.Stats.Count, Power: a.Stats.SinglePower, Restricts: ownType.N("restrict_type"), RestrictRate: ownType.N("restrict_rate")}}
			other := []battle.Army{{Type: defender.Kind, Count: defender.Stats.Count, Power: defender.Stats.SinglePower, Restricts: otherType.N("restrict_type"), RestrictRate: otherType.N("restrict_rate")}}
			win := battle.ArmyPower(own, other, 0, 0) >= battle.ArmyPower(other, own, 0, 0)
			loser, winner := a, defender
			loserRole := r
			if win {
				loser, winner, loserRole = defender, a, enemy
			}
			lose := min(loser.Stats.Count, max(int64(1), (loser.Stats.Count+9)/10))
			lossWin := min(max(int64(0), winner.Stats.Count-1), max(int64(1), (winner.Stats.Count+99)/100))
			loser.Stats.Count -= lose
			winner.Stats.Count -= lossWin
			loser.Stats.Power = int64(float64(loser.Stats.Count) * loser.Stats.SinglePower)
			winner.Stats.Power = int64(float64(winner.Stats.Count) * winner.Stats.SinglePower)
			roles[loser.Account].Set(Key(90041, loser.Kind), loser.Stats.Count)
			roles[winner.Account].Set(Key(90041, winner.Kind), winner.Stats.Count)
			team := func(v *WarPublicArmy, loss int64) any {
				return map[string]any{"roleId": v.RoleID, "power": int64(float64(v.Stats.Count+loss) * v.Stats.SinglePower), "lossInfo": map[string]any{"soldierTid": v.Stats.Soldier, "total": v.Stats.Count + loss, "injury": int64(0), "die": loss, "left": v.Stats.Count}}
			}
			for _, who := range []*WarPublicArmy{a, defender} {
				other := defender
				if who == defender {
					other = a
				}
				myLoss, otherLoss := lossWin, lose
				if who == loser {
					myLoss, otherLoss = lose, lossWin
				}
				w.Notices[who.Account] = append(w.Notices[who.Account], map[string]any{"tid": n.Event, "type": int64(4), "myTeam": team(who, myLoss), "enemyTeam": team(other, otherLoss), "winRoleId": winner.RoleID, "defenders": int64(0), "unionId": who.UnionID, "cityTid": n.City, "posTid": n.Tile, "masterId": int64(0), "award": NewAward()})
			}
			if err = e.warPublicFinish(&w, loser, n, loserRole, at, winner.RoleID); err != nil {
				return err
			}
			if err = warRecordPlayerVictory(shared, roles[winner.Account], loserRole); err != nil {
				return err
			}
			if !win {
				if defender.State == 9 {
					defender.Speed = float64(defender.Stats.Count) * defender.Speed / float64(defender.Stats.Count+lossWin)
					defender.End = at + min(int64(math.Ceil(float64(n.Left)/defender.Speed)), max(int64(0), defender.End-at))
					n.End = defender.End
				}
				continue
			}
		}
		a.State = 9
		a.Arrival = at
		a.Collected = 0
		r.Set(Key(89041, a.Kind), 9)
		cfg := e.Config.Get("GrabCollectEvent", n.Event)
		index := -1
		for i, v := range cfg.A("res") {
			if gameconfig.Number(v) == n.Resource {
				index = i
			}
		}
		if index < 0 || index >= len(cfg.A("rate")) {
			return Deny("collect rate missing")
		}
		a.Speed = float64(gameconfig.Number(cfg.A("rate")[index])) * float64(a.Stats.Count) * (1 + float64(a.CollectBonus)/1000)
		if a.Speed <= 0 {
			return Deny("empty collect troops")
		}
		dur := min(int64(math.Ceil(float64(n.Left)/a.Speed)), e.Config.Get("Soldier", a.Stats.Soldier).N("collect_time_max"))
		if dur <= 0 {
			return Deny("collect duration missing")
		}
		a.End = at + dur
		n.Army = key
		n.RoleID = a.RoleID
		n.Start = at
		n.End = a.End
	}
	return writePrivate(shared, "war:public-collect:v1", w)
}
func (e *Engine) WarPublicCollectDispatch(shared, r *storage.Role, roles map[string]*storage.Role, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 || Get(r, Key(2004, 2013)) == 0 {
		return nil, Deny("public collection locked")
	}
	w, err := readWarPublic(shared)
	if err != nil {
		return nil, err
	}
	n := w.Nodes[args.N("id")]
	kind := args.N("soldierType")
	st := Get(r, Key(89041, kind))
	count := Get(r, Key(90041, kind))
	if n == nil || w.Round != Get(r, 63041) || n.Left <= 0 || args.N("cityTid") != n.City {
		return nil, Deny("invalid collect target")
	}
	if kind < 1 || kind > 4 || (st != 0 && st != 8) || count <= 0 {
		return nil, Deny("collect troops unavailable")
	}
	key := warPublicKey(r, kind)
	if old := w.Armies[key]; old != nil && old.State != 0 {
		return nil, Deny("collector already active")
	}
	if d := w.Armies[n.Army]; d != nil && d.UnionID == Get(r, 1052) {
		return nil, Deny("allied collector owns target")
	}
	path := []int64{}
	for _, v := range args.A("pathList") {
		path = append(path, gameconfig.Number(v))
	}
	if _, err = e.warMassPath(r, n.City, path); err != nil {
		return nil, err
	}
	travel := int64(len(path)) * e.Config.Constants.N("WAR_ROBBER_MOVE_DURATION")
	if travel <= 0 {
		return nil, Deny("collect path missing")
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return nil, err
	}
	bonus, err := e.warPublicCollectBonus(r)
	if err != nil {
		return nil, err
	}
	typ := e.Config.Get("GrabEventType", 4)
	if typ == nil {
		return nil, Deny("collect type missing")
	}
	if cost := typ.N("cost_count"); cost > 0 {
		if err = Spend(r, e.Config.Constants.N("WAR_GRAB_ITEM"), cost); err != nil {
			return nil, err
		}
	}
	a := &WarPublicArmy{Account: r.Account, RoleID: r.ID, UnionID: Get(r, 1052), Round: w.Round, Kind: kind, Node: n.ID, Home: Get(r, 21041), City: n.City, Start: e.Sec(), Arrival: e.Sec() + travel, State: 1, Stats: stats, Path: path, Travel: travel, CollectBonus: bonus}
	w.Armies[key] = a
	if n.Army == "" {
		n.Army = key
		n.RoleID = 0 // Original addCollectMsg treats a previous owner update as completion; ownership starts only on arrival.
		n.Start = a.Arrival
		n.End = 0
	}
	moves, err := readPrivate[map[int64]*WarMovement](r, "war:movement")
	if err != nil {
		return nil, err
	}
	delete(moves, kind)
	if err = writePrivate(r, "war:movement", moves); err != nil {
		return nil, err
	}
	r.Set(Key(89041, kind), 1)
	if err = writePrivate(shared, "war:public-collect:v1", w); err != nil {
		return nil, err
	}
	return true, nil
}
func (e *Engine) WarPublicCollectRecall(shared, r *storage.Role, roles map[string]*storage.Role, kind int64) (any, error) {
	w, err := readWarPublic(shared)
	if err != nil {
		return nil, err
	}
	a := w.Armies[warPublicKey(r, kind)]
	if a == nil || (a.State != 1 && a.State != 9) || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
		return nil, Deny("collector cannot recall")
	}
	n := w.Nodes[a.Node]
	if n == nil {
		return nil, Deny("target missing")
	}
	wasMoving := a.State == 1
	if err = e.warPublicFinish(&w, a, n, r, e.Sec(), 0); err != nil {
		return nil, err
	}
	if wasMoving {
		a.ReturnEnd = e.Sec() + max(int64(1), e.Sec()-a.Start)
	}
	return true, writePrivate(shared, "war:public-collect:v1", w)
}

type WarPublicCollectPush struct {
	World string
	IDs   []int64
}

func WarPublicCollectNotices(shared *storage.Role) (map[string][]any, error) {
	w, err := readWarPublic(shared)
	if err != nil {
		return nil, err
	}
	out := w.Notices
	w.Notices = map[string][]any{}
	return out, writePrivate(shared, "war:public-collect:v1", w)
}

type WarPublicCollectTeamPush struct{ World string }

func (e *Engine) warPublicCollectBonus(r *storage.Role) (int64, error) {
	var bonus int64
	err := e.InventEffects(r, func(effect, arg, value int64) error {
		if effect == 9201 && arg == 128 {
			bonus += value
		}
		return nil
	})
	return bonus, err
}

func WarPublicCollectTeamState(shared *storage.Role) (map[string]string, error) {
	w, err := readWarPublic(shared)
	if err != nil {
		return nil, err
	}
	group := map[string]map[string]*WarPublicArmy{}
	for key, a := range w.Armies {
		if group[a.Account] == nil {
			group[a.Account] = map[string]*WarPublicArmy{}
		}
		group[a.Account][key] = a
	}
	out := map[string]string{}
	for acc, v := range group {
		b, er := json.Marshal(v)
		if er != nil {
			return nil, er
		}
		out[acc] = string(b)
	}
	return out, nil
}
func WarPublicCollectTeamChanges(shared *storage.Role, before map[string]string) ([]string, error) {
	after, err := WarPublicCollectTeamState(shared)
	out := []string{}
	for acc, v := range after {
		if before[acc] != v {
			out = append(out, acc)
		}
		delete(before, acc)
	}
	for acc := range before {
		out = append(out, acc)
	}
	return out, err
}

func (p *WarPublicCollectPush) SharedAccount() string { return p.World }
func (p *WarPublicCollectPush) Refresh(shared *storage.Role) (int, any, error) {
	w, err := readWarPublic(shared)
	if err != nil {
		return 0, nil, err
	}
	out := []any{}
	for _, id := range p.IDs {
		if n := w.Nodes[id]; n != nil {
			out = append(out, n)
		} else {
			out = append(out, map[string]any{"id": id})
		}
	}
	return 800900551, out, nil
}
