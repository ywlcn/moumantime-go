package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

// CityView enriches the network bootstrap without recursing through CityList's
// qualification reader. The report UI divides damage by myCity.soldierHp.
func (e *Engine) ChaosJourneyCityView(world, actor *storage.Role, activity, energy int64) (any, error) {
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, energy)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	if info["tier"].(int64) == 0 {
		return info, nil
	}
	list, err := e.ChaosJourneyCityList(world, actor, activity, 1, info["groupId"].(int64))
	if err != nil {
		return nil, err
	}
	for _, raw := range list.(map[string]any)["cityList"].([]any) {
		row := raw.(map[string]any)
		if row["unionId"] == info["myUnionId"] {
			info["myCity"] = row
			return info, nil
		}
	}
	return nil, fmt.Errorf("qualified chaos guild missing city")
}

func (e *Engine) ChaosJourneyCityReports(world, actor *storage.Role, activity, value int64, op string) (any, error) {
	if op != "cityWarReport" && op != "cityWarUnionContribution" {
		return nil, Deny("unknown chaos report")
	}
	if op == "cityWarReport" && (value < 1 || value > 2) || op == "cityWarUnionContribution" && value < 0 {
		return nil, Deny("invalid chaos report selector")
	}
	v, err := e.ChaosJourneyCityView(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	if info["tier"].(int64) != 1 {
		return nil, Deny("chaos report qualification required")
	}
	own := info["myUnionId"].(int64)
	period, _, _ := e.activityPeriod()
	roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	history, err := readPrivate[*ChaosCityBattleBook](world, chaosCityBattleKey)
	if err != nil {
		return nil, err
	}
	if history == nil || history.Period != period {
		history = &ChaosCityBattleBook{Period: period}
	}
	if op == "cityWarUnionContribution" {
		target := value
		if target == 0 {
			target = own
		}
		guild := roster.Guilds[target]
		if guild == nil || guild.Group != info["groupId"].(int64) {
			return nil, Deny("chaos contribution guild unavailable")
		}
		rows := []any{}
		for player, damage := range history.Contributions[target] {
			if player <= 0 || damage < 0 || damage%1000 != 0 || guild.Members[player] == "" {
				return nil, fmt.Errorf("invalid chaos contribution identity")
			}
			if damage > 0 {
				rows = append(rows, map[string]any{"playerId": player, "contribution": fmt.Sprint(damage)})
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i].(map[string]any), rows[j].(map[string]any)
			ad, bd := history.Contributions[target][a["playerId"].(int64)], history.Contributions[target][b["playerId"].(int64)]
			if ad != bd {
				return ad > bd
			}
			return a["playerId"].(int64) < b["playerId"].(int64)
		})
		return map[string]any{"contributionList": rows}, nil
	}
	sums := map[int64]int64{}
	for _, hit := range history.Hits {
		if hit.Damage <= 0 || hit.Kills <= 0 || hit.Kills > 20 || hit.Damage != hit.Kills*1000 || hit.Player <= 0 || hit.Guild == hit.Target || roster.Guilds[hit.Guild] == nil || roster.Guilds[hit.Target] == nil || roster.Guilds[hit.Guild].Members[hit.Player] == "" {
			return nil, fmt.Errorf("invalid chaos battle report state")
		}
		id := int64(0)
		if value == 1 && hit.Guild == own {
			id = hit.Target
		}
		if value == 2 && hit.Target == own {
			id = hit.Guild
		}
		if id > 0 {
			if sums[id] > math.MaxInt64-hit.Damage {
				return nil, fmt.Errorf("chaos report damage overflow")
			}
			sums[id] += hit.Damage
		}
	}
	cities, err := readPrivate[*ChaosCityStateBook](world, chaosCityStateKey)
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	rows := []any{}
	for id, damage := range sums {
		city := cities.Cities[id]
		if city == nil {
			return nil, fmt.Errorf("chaos report missing actual city")
		}
		name := city.Name
		if guild := unions.Guilds[id]; guild != nil {
			name = guild.Name
		}
		rows = append(rows, map[string]any{"unionId": id, "unionName": name, "serverId": city.Server, "damage": fmt.Sprint(damage)})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].(map[string]any), rows[j].(map[string]any)
		ad, bd := sums[a["unionId"].(int64)], sums[b["unionId"].(int64)]
		if ad != bd {
			return ad > bd
		}
		return a["unionId"].(int64) < b["unionId"].(int64)
	})
	return map[string]any{"reportList": rows}, nil
}
