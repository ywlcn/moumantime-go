package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"time"
)

// Local siege simulation: each configured city NPC count is a squad, not one
// giant combined army. One squad fight per WAR_MOVE_DURATION tick; losses and
// the remaining squads persist, including across a failed or recalled assault.
type WarCityBattle struct {
	RankEvents                                 []WarRankEvent
	Combatants                                 map[int64]map[int64]*WarCityContribution
	Contributions                              map[int64]map[int64]int64
	FirstRanks                                 []WarFirstOccupyRank
	City, Round, Owner, FirstOwner, OccupiedAt int64
	NPC                                        map[int64]int64
	Ownership                                  []WarCityOwnership
}
type WarAssault struct {
	ID, Kind, UnionID, City, Round, Start, End, Kills int64
	Path                                              []int64
	Stats                                             WarSoldierStats
	Finished, Won                                     bool
}
type WarTerritory struct {
	Next    int64
	Cities  map[int64]*WarCityBattle
	Archive map[int64]map[int64]*WarCityBattle
}

func siegeHonorKey(id int64) string { return fmt.Sprintf("siege:%d", id) }

func WarAssaultCompleted(r *storage.Role) (map[int64]bool, error) {
	all, err := readWarAssaults(r)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for _, a := range all {
		if a.Finished && a.Kills > 0 {
			out[a.ID] = true
		}
	}
	return out, nil
}

func (e *Engine) WarAssaultSync(r *storage.Role) error {
	all, err := readWarAssaults(r)
	if err != nil {
		return err
	}
	changed := false
	for kind, a := range all {
		if a.Finished || a.UnionID == Get(r, 1052) && a.Round == Get(r, 63041) {
			continue
		}
		m := &WarMovement{Kind: kind, UnionID: a.UnionID, Round: a.Round, State: 6, Start: a.Path[0], Target: a.City, Path: append([]int64{}, a.Path...)}
		if Get(r, Key(89041, kind)) == 1 {
			m.State = 1
			m.Begin = a.Start
			m.End = a.End
		}
		e.returnWarMovement(r, m)
		moves, er := e.warMovementSync(r)
		if er != nil {
			return er
		}
		moves[kind] = m
		r.Set(Key(89041, kind), m.State)
		a.Finished = true
		changed = true
		if er = writePrivate(r, "war:movement", moves); er != nil {
			return er
		}
	}
	if changed {
		return writePrivate(r, "war:assault", all)
	}
	return nil
}

func readWarTerritory(shared *storage.Role) (*WarTerritory, error) {
	v, err := readPrivate[*WarTerritory](shared, "war:territory")
	if v == nil {
		v = &WarTerritory{}
	}
	if v.Cities == nil {
		v.Cities = map[int64]*WarCityBattle{}
	}
	return v, err
}
func (e *Engine) warCityBattle(v *WarTerritory, r *storage.Role, city int64) (*WarCityBattle, error) {
	row := e.Config.Get("WarCity", city)
	if row == nil {
		return nil, Deny("unknown siege city")
	}
	round := Get(r, 63041)
	c := v.Cities[city]
	if c != nil && c.Round == round {
		return c, nil
	}
	if c != nil && c.Round > round {
		return nil, Deny("older round cannot replace newer territory")
	}
	ids, counts := row.A("npc_list"), row.A("npc_count")
	if Get(r, 62041) != 0 {
		ids, counts = row.A("mess_npc_list"), row.A("mess_npc_count")
	}
	if len(ids) != len(counts) {
		return nil, Deny("invalid siege NPC list")
	}
	if c != nil {
		if v.Archive == nil {
			v.Archive = map[int64]map[int64]*WarCityBattle{}
		}
		if v.Archive[c.Round] == nil {
			v.Archive[c.Round] = map[int64]*WarCityBattle{}
		}
		v.Archive[c.Round][city] = c
	}
	c = &WarCityBattle{City: city, Round: round, NPC: map[int64]int64{}}
	for i, id := range ids {
		tid, n := gameconfig.Number(id), gameconfig.Number(counts[i])
		if e.Config.Get("WarSoldierNpc", tid) == nil || n < 0 {
			return nil, Deny("invalid siege NPC")
		}
		c.NPC[tid] = n
	}
	v.Cities[city] = c
	return c, nil
}
func readWarAssaults(r *storage.Role) (map[int64]*WarAssault, error) {
	v, err := readPrivate[map[int64]*WarAssault](r, "war:assault")
	if v == nil {
		v = map[int64]*WarAssault{}
	}
	return v, err
}

func (e *Engine) WarAssaultDispatch(shared, r *storage.Role, roles map[string]*storage.Role, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if g == nil {
		return nil, Deny("actual union membership required")
	}
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	kind := args.N("soldierType")
	if Get(r, Key(89041, kind)) != 0 {
		return nil, Deny("team already deployed")
	}
	count := Get(r, Key(90041, kind))
	if count <= 0 {
		return nil, Deny("no actual siege soldiers")
	}
	stats, err := e.WarSoldierProjection(r, kind, count)
	if err != nil {
		return nil, err
	}
	if count > Get(r, Key(37041, kind)) {
		return nil, Deny("troops exceed real trained capacity")
	}
	limits := e.Config.Constants.A("WAR_DISPATCH_LIMIT")
	if len(limits) < 2 {
		return nil, Deny("dispatch limit configuration missing")
	}
	minimum := gameconfig.Number(limits[0])*Get(r, Key(37041, kind))/1000 + gameconfig.Number(limits[1])
	morale := min(e.Config.Constants.N("WAR_MORALE_MAX"), max(int64(0), Get(r, 64041)+max(int64(0), e.Sec()-Get(r, 65041))/max(int64(1), e.Config.Constants.N("WAR_MORALE_RECOVERY_SEC"))))
	needs, rates := e.Config.Constants.A("WAR_MORALE_NEED_MIN"), e.Config.Constants.A("WAR_MORALE_SOLDIER_RATE")
	for i, n := range needs {
		if morale >= gameconfig.Number(n) && i < len(rates) {
			minimum = max(minimum, Get(r, Key(37041, kind))*gameconfig.Number(rates[i])/1000)
			break
		}
	}
	if count < minimum {
		return nil, Deny("siege soldiers below configured minimum")
	}
	path := []int64{}
	for _, x := range args.A("pathList") {
		path = append(path, gameconfig.Number(x))
	}
	landingOrder, landingOK := e.warDeclared(shared, r, Get(r, 25041))
	landing := landingOK && landingOrder.From == landingOrder.To && len(path) == 1 && path[0] == Get(r, 25041)
	if len(path) < 2 && !landing {
		return nil, Deny("siege path requires another city")
	}
	city := path[len(path)-1]
	duration, err := e.warCityPath(r, city, path)
	if err != nil {
		return nil, err
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	target, err := e.warCityBattle(world, r, city)
	if err != nil {
		return nil, err
	}
	if target.Owner != 0 && target.Owner != g.ID {
		if _, ok := e.warDeclared(shared, r, city); !ok {
			return nil, Deny("declared player war required for an occupied city")
		}
	}
	friendly := map[int64]bool{}
	for _, member := range g.Members {
		p := roles[member.Account]
		if p == nil {
			return nil, ErrUnionParticipants
		}
		friendly[Get(p, 21041)] = true
		friendly[Get(p, 25041)] = true
	}
	for id, c := range world.Cities {
		if c.Round == Get(r, 63041) && c.Owner == g.ID {
			friendly[id] = true
		}
	}
	if friendly[city] && !landing {
		return nil, Deny("use defense for friendly city")
	}
	for _, id := range path[:len(path)-1] {
		if !friendly[id] {
			return nil, Deny("siege route crosses unowned territory")
		}
	}
	if err := e.warCityOpeningCheck(r, city); err != nil {
		return nil, err
	}
	if err := e.warCenterBattleDayCheck(r, city); err != nil {
		return nil, err
	}
	all, err := readWarAssaults(r)
	if err != nil {
		return nil, err
	}
	world.Next++
	a := &WarAssault{ID: world.Next, Kind: kind, UnionID: g.ID, City: city, Round: Get(r, 63041), Start: e.Sec(), End: e.Sec() + duration, Path: path, Stats: stats}
	if order, ok := e.warDeclared(shared, r, city); ok {
		a.End = max(a.End, order.Fight)
	}
	all[kind] = a
	r.Set(Key(89041, kind), 1)
	// Local simulation consumes one configured morale unit per new offensive deployment.
	r.Set(64041, max(int64(0), morale-e.Config.Constants.N("WAR_MORALE_REDUCE")))
	r.Set(65041, e.Sec())
	if err = writePrivate(r, "war:assault", all); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "war:territory", world); err != nil {
		return nil, err
	}
	return warAssaultView(r, a), nil
}
func warAssaultView(r *storage.Role, a *WarAssault) map[string]any {
	return map[string]any{"roleId": r.ID, "unionId": a.UnionID, "soldierType": a.Kind, "soldierCount": Get(r, Key(90041, a.Kind)), "state": Get(r, Key(89041, a.Kind)), "targetType": int64(0), "targetParam": int64(0), "start": a.Path[0], "target": a.City, "startTime": a.Start, "endTime": a.End, "pathList": a.Path, "food": Get(r, Key(91041, a.Kind))}
}

func (e *Engine) siegeNPCArmy(r *storage.Role, tid int64) ([]battle.Army, error) {
	row := e.Config.Get("WarSoldierNpc", tid)
	ids, counts, powers := row.A("soldier_tid_list"), row.A("soldier_count_list"), row.A("per_power_list")
	if len(ids) == 0 || len(ids) != len(counts) || len(ids) != len(powers) {
		return nil, Deny("invalid NPC squad")
	}
	rate, best := int64(1000), int64(-1)
	for _, v := range e.Config.Tables["WarNpcRate"] {
		if v.N("round") <= Get(r, 52041) && v.N("round") > best && v.N("day") == row.N("day") {
			best, rate = v.N("round"), v.N("rate")
		}
	}
	out := []battle.Army{}
	for i, id := range ids {
		s := e.Config.Get("Soldier", gameconfig.Number(id))
		kind := s.N("type")
		typ := e.Config.Get("SoldierType", kind)
		n := int64(math.Floor(float64(gameconfig.Number(counts[i])*rate)/10000+0.5)) * 10
		if n <= 0 || typ == nil {
			return nil, Deny("invalid scaled NPC soldiers")
		}
		out = append(out, battle.Army{Type: kind, Count: n, Power: float64(gameconfig.Number(powers[i])), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")})
	}
	return out, nil
}

// Persistent End and globally allocated ID define a total world event order.
func (e *Engine) WarAssaultSettle(shared, actor *storage.Role, roles map[string]*storage.Role) error {
	if err := e.WarAutoDeploy(shared, actor, roles); err != nil {
		return err
	}
	for step := 0; step < 120; step++ {
		var selected *WarAssault
		var owner *storage.Role
		for _, r := range roles {
			if r.Account == shared.Account {
				continue
			}
			all, err := readWarAssaults(r)
			if err != nil {
				return err
			}
			for _, a := range all {
				if a.Finished || a.End > e.Sec() {
					continue
				}
				if selected == nil || a.End < selected.End || (a.End == selected.End && a.ID < selected.ID) {
					selected, owner = a, r
				}
			}
		}
		if selected == nil {
			return nil
		}
		tick := *e
		eventTime := selected.End
		tick.Now = func() time.Time { return time.Unix(eventTime, 0) }
		if err := tick.warAssaultStep(shared, owner, roles, selected.Kind); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) warAssaultStep(shared, r *storage.Role, roles map[string]*storage.Role, selectedKind int64) error {
	all, err := readWarAssaults(r)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return nil
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(r.ID)
	for kind, a := range all {
		if kind != selectedKind {
			continue
		}
		if a.Finished {
			continue
		}
		if a.End > e.Sec() {
			continue
		}
		c, er := e.warCityBattle(world, r, a.City)
		if er != nil {
			return er
		}
		finished := g == nil || g.ID != a.UnionID || a.Round != Get(r, 63041)
		playerFight := c.Owner != 0 && c.Owner != a.UnionID
		if !finished && playerFight {
			var er error
			finished, a.Won, er = e.warPlayerDefenderStep(shared, r, roles, a, c)
			if er != nil {
				return er
			}
		}
		for step := 0; !playerFight && !finished && a.End <= e.Sec() && step < 1; step++ {
			npc := int64(0)
			for tid, n := range c.NPC {
				if n > 0 && (npc == 0 || tid < npc) {
					npc = tid
				}
			}
			if npc == 0 {
				a.Won = true
				finished = true
				break
			}
			enemy, er := e.siegeNPCArmy(r, npc)
			if er != nil {
				return er
			}
			count := Get(r, Key(90041, kind))
			typ := e.Config.Get("SoldierType", kind)
			own := []battle.Army{{Type: kind, Count: count, Power: float64(a.Stats.Power) / float64(a.Stats.Count), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")}}
			ownPower, enemyPower := battle.ArmyPower(own, enemy, 0, 0), battle.ArmyPower(enemy, own, 0, 0)
			win := count > 0 && ownPower >= enemyPower
			loss := (count + 9) / 10
			if win {
				loss = max(int64(1), (count+99)/100)
				c.NPC[npc]--
				a.Kills++
				if c.Contributions == nil {
					c.Contributions = map[int64]map[int64]int64{}
				}
				if c.Contributions[a.UnionID] == nil {
					c.Contributions[a.UnionID] = map[int64]int64{}
				}
				c.Contributions[a.UnionID][r.ID]++
			} else {
				finished = true
			}
			enemyCount := int64(0)
			for _, squad := range enemy {
				enemyCount += squad.Count
			}
			if er := e.warRecordFight(r, a, c, npc, count, loss, enemyCount, int64(enemyPower), win); er != nil {
				return er
			}
			r.Set(Key(90041, kind), max(int64(0), count-loss))
			r.Set(Key(89041, kind), 5)
			a.End += max(int64(1), e.Config.Constants.N("WAR_MOVE_DURATION"))
		}
		if !finished && !playerFight {
			left := int64(0)
			for _, n := range c.NPC {
				left += n
			}
			if left == 0 {
				a.Won = true
				finished = true
			}
		}
		if finished {
			a.Finished = true
			m := &WarMovement{Kind: kind, UnionID: a.UnionID, Round: a.Round, State: 6, Start: a.Path[0], Target: a.City, Path: append([]int64{}, a.Path...)}
			if a.Won {
				firstCapture := c.FirstOwner == 0
				if er := warSetCityOwner(c, a.UnionID, e.Sec()); er != nil {
					return er
				}
				if c.FirstOwner == 0 {
					c.FirstOwner = a.UnionID
					c.FirstRanks = warFirstRanks(c, a.UnionID)
				}
				if er := e.warRecordCapture(shared, c, a.UnionID, firstCapture); er != nil {
					return er
				}
			} else {
				e.returnWarMovement(r, m)
			}
			movements, er := e.warMovementSync(r)
			if er != nil {
				return er
			}
			movements[kind] = m
			r.Set(Key(89041, kind), m.State)
			if er = writePrivate(r, "war:movement", movements); er != nil {
				return er
			}
			if a.Kills > 0 && g != nil && g.ID == a.UnionID {
				if er = e.RecordUnionHonor(shared, roles, fmt.Sprintf("siege:%d", a.ID), g.ID, a.Kills, 0); er != nil {
					return er
				}
			}
		}
	}
	if err = writePrivate(r, "war:assault", all); err != nil {
		return err
	}
	return writePrivate(shared, "war:territory", world)
}

func WarAssaultTeams(r *storage.Role) ([]any, error) {
	all, err := readWarAssaults(r)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, a := range all {
		if !a.Finished {
			out = append(out, warAssaultView(r, a))
		}
	}
	return out, nil
}

func WarAssaultParticipants(shared *storage.Role) ([]string, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, g := range u.Guilds {
		for _, m := range g.Members {
			if m.Account != "" {
				set[m.Account] = true
			}
		}
	}
	mass, err := readWarMass(shared)
	if err != nil {
		return nil, err
	}
	for _, room := range mass.Rooms {
		if !room.Finished {
			for _, member := range room.Members {
				if member.Account != "" {
					set[member.Account] = true
				}
			}
		}
	}
	for _, acc := range WarPublicCollectParticipants(shared) {
		set[acc] = true
	}
	out := []string{}
	for acc := range set {
		out = append(out, acc)
	}
	return out, nil
}
func WarAssaultWorldCompleted(roles map[string]*storage.Role) (map[int64]bool, error) {
	out := map[int64]bool{}
	for _, r := range roles {
		done, err := WarAssaultCompleted(r)
		if err != nil {
			return nil, err
		}
		for id := range done {
			out[id] = true
		}
	}
	return out, nil
}
