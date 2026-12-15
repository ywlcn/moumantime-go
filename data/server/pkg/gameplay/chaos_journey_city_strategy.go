package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type ChaosStrategyPush struct {
	World         string
	Period, Group int64
	Data          map[string]any
	Engine        *Engine
}

func (e *Engine) ChaosStrategyNotice(world string, data map[string]any) *ChaosStrategyPush {
	period, _, _ := e.activityPeriod()
	return &ChaosStrategyPush{world, period, data["logGroupId"].(int64), data, e}
}
func (p *ChaosStrategyPush) ForRole(world, actor *storage.Role) (any, error) {
	period, end, _ := p.Engine.activityPeriod()
	if period != p.Period || p.Engine.Sec() >= end {
		return nil, nil
	}
	roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	id := Get(actor, 1052)
	if roster == nil || roster.Period != period {
		return nil, nil
	}
	g := roster.Guilds[id]
	u := unions.Guilds[id]
	if g == nil || u == nil || g.Group != p.Group || g.Members[actor.ID] != actor.Account || u.Members[actor.ID].Account != actor.Account {
		return nil, nil
	}
	cities, err := readPrivate[*ChaosCityStateBook](world, chaosCityStateKey)
	if err != nil {
		return nil, err
	}
	if cities == nil || cities.Period != period {
		return nil, nil
	}
	out := map[string]any{}
	for k, v := range p.Data {
		out[k] = v
	}
	rows := []map[string]any{}
	for _, r := range p.Data["targetList"].([]map[string]any) {
		id := r["unionId"].(int64)
		c := cities.Cities[id]
		f := roster.Guilds[id]
		if c == nil || f == nil {
			return nil, nil
		}
		maximum := c.BaseHP + chaosCityConfig(f.Level).N("hpAdd")
		row := map[string]any{}
		for k, v := range r {
			row[k] = v
		}
		row["targetCurHp"] = fmt.Sprint(max(int64(0), maximum-c.Damage))
		row["targetMaxHp"] = fmt.Sprint(maximum)
		row["targetRuined"] = c.Damage >= maximum
		rows = append(rows, row)
	}
	out["targetList"] = rows
	delete(out, "awardData")
	return out, nil
}

// Strategy coefficients are local rules: self 1, strongest/sum 1, cap self*10.
// The caller locks every actual frozen group member, actor and shared world.
func (e *Engine) ChaosCityStrategy(world, actor *storage.Role, roles map[string]*storage.Role, activity, target int64) (any, error) {
	period, end, _ := e.activityPeriod()
	if activity != 818 || target < 0 || e.Sec() < period+86400 || e.Sec() >= end {
		return nil, Deny("chaos strategy window closed")
	}
	top, err := e.ChaosCityTopInfo(world, actor, roles, activity)
	if err != nil {
		return nil, err
	}
	raw, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := raw.(map[string]any)
	own, group := info["myUnionId"].(int64), info["groupId"].(int64)
	if target == own {
		return nil, Deny("chaos own city strategy forbidden")
	}
	power, err := strconv.ParseInt(info["attackPower"].(string), 10, 64)
	if err != nil {
		return nil, err
	}
	if power < 1000 || power > math.MaxInt64/60 {
		return nil, Deny("chaos strategy power outside safe range")
	}
	allies := top.(map[string]any)["topOneInfoList"].([]any)
	sum, strongest := int64(0), int64(0)
	players := []any{}
	for _, v := range allies {
		r := v.(map[string]any)
		p, er := strconv.ParseInt(r["fightValue"].(string), 10, 64)
		if er != nil || p < 0 || sum > math.MaxInt64-p {
			return nil, fmt.Errorf("invalid chaos ally power")
		}
		sum += p
		if p > strongest {
			strongest = p
		}
		players = append(players, map[string]any{"playerId": r["roleId"], "unionId": r["unionId"]})
	}
	extra := sum
	if target == 0 {
		extra = strongest
	}
	limit := power * 10
	attack := limit
	if extra < limit-power {
		attack = power + extra
	}
	attack = attack / 1000 * 1000
	list, err := e.ChaosJourneyCityList(world, actor, activity, 1, group)
	if err != nil {
		return nil, err
	}
	targets := []map[string]any{}
	damage, kills := int64(0), int64(0)
	for _, v := range list.(map[string]any)["cityList"].([]any) {
		r := v.(map[string]any)
		id := r["unionId"].(int64)
		if id == own || target != 0 && target != id {
			continue
		}
		hp, er := strconv.ParseInt(r["curHp"].(string), 10, 64)
		if er != nil || hp < 0 || hp%1000 != 0 {
			return nil, fmt.Errorf("invalid strategy guard health")
		}
		if hp == 0 {
			continue
		}
		hit := min(hp, attack)
		if hit == 0 {
			continue
		}
		damage += hit
		kills += hit / 1000
		targets = append(targets, map[string]any{"unionId": id, "damage": fmt.Sprint(hit), "killSoldier": hit / 1000, "targetCurHp": fmt.Sprint(hp - hit), "targetMaxHp": r["maxHp"], "targetRuined": hp == hit})
	}
	if len(targets) == 0 {
		return nil, Deny("chaos strategy has no living target")
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i]["unionId"].(int64) < targets[j]["unionId"].(int64) })
	cities, err := readPrivate[*ChaosCityStateBook](world, chaosCityStateKey)
	if err != nil {
		return nil, err
	}
	book, err := readPrivate[*ChaosCityBattleBook](world, chaosCityBattleKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != period {
		book = &ChaosCityBattleBook{Period: period, Contributions: map[int64]map[int64]int64{}}
	}
	if book.Contributions == nil {
		book.Contributions = map[int64]map[int64]int64{}
	}
	if book.Contributions[own] == nil {
		book.Contributions[own] = map[int64]int64{}
	}
	old := book.Contributions[own][actor.ID]
	if old < 0 || old > math.MaxInt64-damage {
		return nil, fmt.Errorf("invalid chaos strategy contribution")
	}
	for _, r := range targets {
		id := r["unionId"].(int64)
		if cities == nil || cities.Period != period || cities.Cities[id] == nil || cities.Cities[id].Union != id || cities.Cities[id].Group != group {
			return nil, fmt.Errorf("invalid strategy city")
		}
	}
	if err = Spend(actor, 176083, 1); err != nil {
		return nil, err
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, kills); err != nil {
		return nil, err
	}
	for _, r := range targets {
		id := r["unionId"].(int64)
		hit, _ := strconv.ParseInt(r["damage"].(string), 10, 64)
		if cities == nil || cities.Period != period || cities.Cities[id] == nil || cities.Cities[id].Group != group {
			return nil, fmt.Errorf("invalid chaos strategy city identity")
		}
		cities.Cities[id].Damage += hit
		book.Hits = append(book.Hits, ChaosCityHit{actor.ID, own, id, hit, hit / 1000, e.Sec() * 1000})
	}
	if len(book.Hits) > 200 {
		book.Hits = book.Hits[len(book.Hits)-200:]
	}
	book.Contributions[own][actor.ID] += damage
	if err = writePrivate(world, chaosCityStateKey, cities); err != nil {
		return nil, err
	}
	if err = writePrivate(world, chaosCityBattleKey, book); err != nil {
		return nil, err
	}
	return map[string]any{"targetUnionId": target, "totalDamage": fmt.Sprint(damage), "totalKillSoldier": kills, "targetList": targets, "awardData": award, "logRound": (e.Sec()-period)/86400 + 1, "logTier": int64(1), "logGroupId": group, "activityId": activity, "casterPlayerId": actor.ID, "casterUnionId": own, "unionPlayerList": players}, nil
}
