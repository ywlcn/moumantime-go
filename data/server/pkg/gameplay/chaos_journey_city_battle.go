package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"strconv"
)

const chaosCityBattleKey = "chaos-journey:city-battle:v1"

type ChaosCityHit struct{ Player, Guild, Target, Damage, Kills, At int64 }
type ChaosCityBattleBook struct {
	Period        int64
	Hits          []ChaosCityHit
	Contributions map[int64]map[int64]int64
}

func (e *Engine) ChaosJourneyCityAttack(world, actor *storage.Role, activity, target, energy int64) (any, error) {
	period, end, _ := e.activityPeriod()
	if activity != 818 || energy != 0 || e.Sec() < period+86400 || e.Sec() >= end {
		return nil, Deny("chaos city combat window closed")
	}
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	own, group := info["myUnionId"].(int64), info["groupId"].(int64)
	if info["tier"].(int64) != 1 || target <= 0 || target == own {
		return nil, Deny("chaos attack participant unavailable")
	}
	power, err := strconv.ParseInt(info["attackPower"].(string), 10, 64)
	if err != nil {
		return nil, err
	}
	if power < 1000 {
		return nil, Deny("chaos attack power below one guard")
	}
	list, err := e.ChaosJourneyCityList(world, actor, activity, 1, group)
	if err != nil {
		return nil, err
	}
	var hp, maxHP int64
	found := false
	for _, raw := range list.(map[string]any)["cityList"].([]any) {
		row := raw.(map[string]any)
		if row["unionId"].(int64) == target {
			hp, err = strconv.ParseInt(row["curHp"].(string), 10, 64)
			if err != nil {
				return nil, err
			}
			maxHP, err = strconv.ParseInt(row["maxHp"].(string), 10, 64)
			if err != nil {
				return nil, err
			}
			found = true
			break
		}
	}
	if !found || hp <= 0 {
		return nil, Deny("chaos target city unavailable")
	}
	if hp%1000 != 0 {
		return nil, fmt.Errorf("chaos guard health not integral")
	}
	kills := min(power/1000, int64(20), hp/1000)
	damage := kills * 1000
	if kills <= 0 {
		return nil, Deny("chaos target has no guard")
	}
	cities, err := readPrivate[*ChaosCityStateBook](world, chaosCityStateKey)
	if err != nil {
		return nil, err
	}
	if cities == nil || cities.Period != period || cities.Cities[target] == nil || cities.Cities[target].Union != target || cities.Cities[target].Group != group {
		return nil, fmt.Errorf("inconsistent chaos city health identity")
	}
	history, err := readPrivate[*ChaosCityBattleBook](world, chaosCityBattleKey)
	if err != nil {
		return nil, err
	}
	if history == nil || history.Period != period {
		history = &ChaosCityBattleBook{Period: period, Contributions: map[int64]map[int64]int64{}}
	}
	if history.Contributions == nil {
		history.Contributions = map[int64]map[int64]int64{}
	}
	if history.Contributions[own] == nil {
		history.Contributions[own] = map[int64]int64{}
	}
	if history.Contributions[own][actor.ID] < 0 || history.Contributions[own][actor.ID] > math.MaxInt64-damage {
		return nil, fmt.Errorf("invalid chaos contribution state")
	}
	// Caller holds both world and actor in one durable transaction. No mutation
	// is acknowledged before the HP, cost, reward and report commit together.
	if err = Spend(actor, 176050, 1); err != nil {
		return nil, err
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, kills); err != nil {
		return nil, err
	}
	cities.Cities[target].Damage += damage
	if err = writePrivate(world, chaosCityStateKey, cities); err != nil {
		return nil, err
	}
	history.Contributions[own][actor.ID] += damage
	history.Hits = append(history.Hits, ChaosCityHit{actor.ID, own, target, damage, kills, e.Sec() * 1000})
	if len(history.Hits) > 200 {
		history.Hits = history.Hits[len(history.Hits)-200:]
	}
	if err = writePrivate(world, chaosCityBattleKey, history); err != nil {
		return nil, err
	}
	return map[string]any{"damage": damage, "killSoldier": kills, "attackPower": power, "targetCurHp": fmt.Sprint(hp - damage), "targetMaxHp": fmt.Sprint(maxHP), "awardData": award, "killAwardDataList": []any{}}, nil
}
