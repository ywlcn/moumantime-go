package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Replenish only units physically at their home. These are transfers from the
// same natural/extra reserve balances used by WarSummon, never created troops.
func (e *Engine) warAutoReplenish(r *storage.Role, kind int64) error {
	status := Get(r, Key(89041, kind))
	if status != 0 && status != 8 {
		return Deny("automatic refill requires home")
	}
	if err := e.WarFoundationSync(r); err != nil {
		return err
	}
	count := max(int64(0), min(Get(r, Key(37041, kind))-Get(r, Key(90041, kind)), Get(r, 76041)+Get(r, 79041)))
	if count <= 0 {
		return nil
	}
	natural := min(count, Get(r, 76041))
	r.Set(76041, Get(r, 76041)-natural)
	r.Set(79041, Get(r, 79041)-(count-natural))
	r.Set(Key(90041, kind), Get(r, Key(90041, kind))+count)
	return nil
}

func (e *Engine) WarAutoDeploy(shared, actor *storage.Role, roles map[string]*storage.Role) error {
	if err := e.WarOrdersSync(shared, roles); err != nil {
		return err
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	ids := []string{}
	for acc := range roles {
		if acc != shared.Account {
			ids = append(ids, acc)
		}
	}
	sort.Strings(ids)
	for _, acc := range ids {
		r := roles[acc]
		if Get(r, Key(2004, 5006)) == 0 || Get(r, 16042) != 12 || Get(r, 48041) > e.Sec() {
			continue
		}
		armies, er := readWarAssaults(r)
		if er != nil {
			return er
		}
		for kind := int64(1); kind <= 4; kind++ {
			a := armies[kind]
			if Get(r, Key(20041, kind)) == 0 || Get(r, Key(89041, kind)) != 0 || a == nil || !a.Finished || a.Won || a.Round != Get(r, 63041) || a.UnionID != Get(r, 1052) {
				continue
			}
			c := world.Cities[a.City]
			if c == nil || c.Round != a.Round || c.Owner == a.UnionID {
				continue
			}
			if c.Owner != 0 {
				if _, ok := e.warDeclared(shared, r, a.City); !ok {
					continue
				}
			}
			beforeRaw, er := cloneWarAutoRole(r)
			if er != nil {
				return er
			}
			if er = e.warAutoReplenish(r, kind); er != nil {
				return er
			}
			args := gameconfig.Row{"soldierType": kind, "pathList": anyWarPath(a.Path)}
			if _, er = e.WarAssaultDispatch(shared, r, roles, args); er != nil {
				if !IsRefusal(er) {
					return er
				}
				*r = *beforeRaw
			}
		}
	}
	return nil
}
func anyWarPath(path []int64) []any {
	out := []any{}
	for _, v := range path {
		out = append(out, v)
	}
	return out
}

// One actual defender per persisted siege tick, stable role/kind order. Losing
// defenders retreat; an undefended occupied city can then change hands.
func (e *Engine) warPlayerDefenderStep(shared, r *storage.Role, roles map[string]*storage.Role, a *WarAssault, c *WarCityBattle) (bool, bool, error) {
	order, ok := e.warDeclared(shared, r, a.City)
	if !ok {
		return true, false, nil
	}
	if e.Sec() < order.Fight {
		a.End = order.Fight
		return false, false, nil
	}
	accounts := []string{}
	for acc := range roles {
		if acc != shared.Account {
			accounts = append(accounts, acc)
		}
	}
	sort.Slice(accounts, func(i, j int) bool { return roles[accounts[i]].ID < roles[accounts[j]].ID })
	var defender *storage.Role
	kind := int64(0)
	for _, acc := range accounts {
		other := roles[acc]
		if Get(other, 1052) != c.Owner || Get(other, 63041) != a.Round {
			continue
		}
		moves, err := e.warMovementSync(other)
		if err != nil {
			return false, false, err
		}
		for k := int64(1); k <= 4; k++ {
			status := Get(other, Key(89041, k))
			if Get(other, 21041) == a.City && Get(other, Key(33041, k)) != 0 && (status == 0 || status == 8) && Get(other, 48041) <= e.Sec() {
				if err = e.warAutoReplenish(other, k); err != nil {
					return false, false, err
				}
				if Get(other, Key(90041, k)) > 0 {
					moves[k] = &WarMovement{Kind: k, UnionID: c.Owner, Round: a.Round, State: 8, Start: a.City, Target: a.City, Path: []int64{}}
					other.Set(Key(89041, k), 8)
					status = 8
					if err = writePrivate(other, "war:movement", moves); err != nil {
						return false, false, err
					}
				}
			}
			m := moves[k]
			if m != nil && m.Target == a.City && (status == 6 || status == 8) && m.State == status && Get(other, Key(90041, k)) > 0 {
				defender = other
				kind = k
				break
			}
		}
		if defender != nil {
			break
		}
	}
	if defender == nil {
		return true, Get(r, Key(90041, a.Kind)) > 0, nil
	}
	count, otherCount := Get(r, Key(90041, a.Kind)), Get(defender, Key(90041, kind))
	ownStats, err := e.WarSoldierProjection(r, a.Kind, count)
	if err != nil {
		return false, false, err
	}
	otherStats, err := e.WarSoldierProjection(defender, kind, otherCount)
	if err != nil {
		return false, false, err
	}
	army := func(k, n int64, s WarSoldierStats) []battle.Army {
		typ := e.Config.Get("SoldierType", k)
		return []battle.Army{{Type: k, Count: n, Power: float64(s.Power) / float64(max(int64(1), n)), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")}}
	}
	own, enemy := army(a.Kind, count, ownStats), army(kind, otherCount, otherStats)
	ownPower, otherPower := battle.ArmyPower(own, enemy, 0, 0), battle.ArmyPower(enemy, own, 0, 0)
	win := count > 0 && ownPower >= otherPower
	loss, otherLoss := max(int64(1), (count+9)/10), max(int64(1), (otherCount+99)/100)
	if win {
		loss, otherLoss = max(int64(1), (count+99)/100), max(int64(1), (otherCount+9)/10)
	}
	loss = min(count, loss)
	otherLoss = min(otherCount, otherLoss)
	r.Set(Key(90041, a.Kind), count-loss)
	defender.Set(Key(90041, kind), otherCount-otherLoss)
	ownRec := WarRecordTeam{Tid: ownStats.Soldier, Power: int64(ownPower), Total: count, Die: loss, Left: count - loss}
	otherRec := WarRecordTeam{Tid: otherStats.Soldier, Power: int64(otherPower), Total: otherCount, Die: otherLoss, Left: otherCount - otherLoss}
	if err = e.warPlayerRecord(shared, r, defender, a, c, ownRec, otherRec, win); err != nil {
		return false, false, err
	}
	if win {
		a.Kills++
		moves, er := e.warMovementSync(defender)
		if er != nil {
			return false, false, er
		}
		m := moves[kind]
		if m.State == 8 {
			m.State = 2
			m.Begin = e.Sec()
			m.End = e.Sec() + max(int64(1), e.Config.Constants.N("WAR_MOVE_DURATION"))
			m.Path = []int64{a.City}
			m.Start = a.City
			m.Target = a.City
		} else {
			e.returnWarMovement(defender, m)
		}
		defender.Set(Key(89041, kind), m.State)
		if er = writePrivate(defender, "war:movement", moves); er != nil {
			return false, false, er
		}
	}
	r.Set(Key(89041, a.Kind), 5)
	a.End += max(int64(1), e.Config.Constants.N("WAR_MOVE_DURATION"))
	return !win, false, nil
}
func (e *Engine) warPlayerRecord(shared, r, other *storage.Role, a *WarAssault, c *WarCityBattle, own, enemy WarRecordTeam, win bool) error {
	notices, err := readPrivate[map[string][]any](shared, "war:order-battles:v1")
	if err != nil {
		return err
	}
	if notices == nil {
		notices = map[string][]any{}
	}
	for i, who := range []*storage.Role{r, other} {
		us, them, rival, won := own, enemy, other, win
		if i == 1 {
			us, them, rival, won = enemy, own, r, !win
		}
		all, err := readPrivate[[]WarPersonalRecord](who, "war:records")
		if err != nil {
			return err
		}
		score := int64(0)
		if won {
			score = 1
		}
		key := fmt.Sprintf("pvp:%d:%d:%d", a.ID, e.Sec(), who.ID)
		for _, old := range all {
			if old.Key == key {
				return Deny("duplicate player battle")
			}
		}
		all = append(all, WarPersonalRecord{Key: key, Time: e.Sec(), RoleID: who.ID, Win: won, Team: us, Tid: us.Tid, Attack: &WarCityAttackRecord{Tid: a.City, Score: score, FightInfo: WarFightDetail{OtherRid: rival.ID, OtherTeam: them}}})
		limit := max(int64(1), e.Config.Constants.N("WAR_MY_RECORD"))
		if int64(len(all)) > limit {
			all = all[len(all)-int(limit):]
		}
		if err = writePrivate(who, "war:records", all); err != nil {
			return err
		}
		who.Set(30041, Get(who, 30041)+score)
		if c.Combatants == nil {
			c.Combatants = map[int64]map[int64]*WarCityContribution{}
		}
		g := Get(who, 1052)
		if c.Combatants[g] == nil {
			c.Combatants[g] = map[int64]*WarCityContribution{}
		}
		v := c.Combatants[g][who.ID]
		if v == nil {
			v = &WarCityContribution{}
			c.Combatants[g][who.ID] = v
		}
		c.RankEvents = append(c.RankEvents, WarRankEvent{At: e.Sec(), Union: g, Role: who.ID, Score: score, Kill: them.Die, Die: us.Die})
		v.Score += score
		v.Kill += them.Die
		v.Die += us.Die
		team := func(role int64, v WarRecordTeam) any {
			return map[string]any{"roleId": role, "power": v.Power, "lossInfo": map[string]any{"soldierTid": v.Tid, "total": v.Total, "injury": v.Hurt, "die": v.Die, "left": v.Left}}
		}
		winner := r.ID
		if !win {
			winner = other.ID
		}
		notices[who.Account] = append(notices[who.Account], map[string]any{"tid": a.City, "type": int64(0), "cityTid": a.City, "posTid": int64(0), "myTeam": team(who.ID, us), "enemyTeam": team(rival.ID, them), "winRoleId": winner, "defenders": int64(0), "unionId": Get(who, 1052), "masterId": int64(0)})
		if len(notices[who.Account]) > 200 {
			notices[who.Account] = notices[who.Account][len(notices[who.Account])-200:]
		}
	}
	if err = writePrivate(shared, "war:order-battles:v1", notices); err != nil {
		return err
	}
	if win {
		return warRecordPlayerVictory(shared, r, other)
	}
	return warRecordPlayerVictory(shared, other, r)
}

func WarOrderBattleNotices(shared *storage.Role) (map[string][]any, error) {
	out, err := readPrivate[map[string][]any](shared, "war:order-battles:v1")
	if err != nil {
		return nil, err
	}
	return out, writePrivate(shared, "war:order-battles:v1", map[string][]any{})
}

func cloneWarAutoRole(r *storage.Role) (*storage.Role, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	var out storage.Role
	err = json.Unmarshal(b, &out)
	return &out, err
}
