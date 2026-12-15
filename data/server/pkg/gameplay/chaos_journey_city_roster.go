package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

// Only the frozen group's real accounts are locked; no global role scan.
func (e *Engine) ChaosCityRosterAccounts(world, actor *storage.Role, activity, tier, group int64, defense bool) ([]string, error) {
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	if defense {
		if info["tier"].(int64) != 1 {
			return nil, Deny("chaos defense qualification required")
		}
		tier = 1
		group = info["groupId"].(int64)
	}
	if tier != 1 || group < 1 {
		return nil, Deny("chaos group unavailable")
	}
	b, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	accounts := map[string]bool{}
	found := false
	for _, g := range b.Guilds {
		if g == nil || g.Group != group || defense && g.ID != info["myUnionId"].(int64) {
			continue
		}
		found = true
		if len(g.Members) > 512 {
			return nil, Deny("chaos roster too large")
		}
		for id, a := range g.Members {
			if id <= 0 || a == "" || a == world.Account {
				return nil, fmt.Errorf("invalid chaos roster identity")
			}
			accounts[a] = true
		}
	}
	if !found || len(accounts) > 3072 {
		return nil, Deny("chaos group unavailable")
	}
	out := []string{}
	for a := range accounts {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) ChaosCityRosterView(world, actor *storage.Role, roles map[string]*storage.Role, activity, tier, group int64, defense bool) (any, error) {
	if _, err := e.ChaosCityRosterAccounts(world, actor, activity, tier, group, defense); err != nil {
		return nil, err
	}
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	if defense {
		tier = 1
		group = info["groupId"].(int64)
	}
	v, err = e.ChaosJourneyCityList(world, actor, activity, tier, group)
	if err != nil {
		return nil, err
	}
	roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	history, err := readPrivate[*ChaosCityBattleBook](world, chaosCityBattleKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if history == nil || history.Period != period {
		history = &ChaosCityBattleBook{Period: period}
	}
	rows := []any{}
	for _, raw := range v.(map[string]any)["cityList"].([]any) {
		city := raw.(map[string]any)
		id := city["unionId"].(int64)
		if defense && id != info["myUnionId"].(int64) {
			continue
		}
		g := roster.Guilds[id]
		u := unions.Guilds[id]
		members := []any{}
		power := int64(0)
		for rid, account := range g.Members {
			if u == nil || u.Members[rid].Account != account {
				continue
			}
			r := roles[account]
			if r == nil || r.ID != rid || r.Account != account {
				return nil, Deny("chaos member unavailable")
			}
			team, er := e.FormationBattleTeam(r, 1)
			if er != nil {
				return nil, er
			}
			p := int64(0)
			for _, giant := range team.Giants {
				if giant.Power < 0 || p > math.MaxInt64-giant.Power {
					return nil, fmt.Errorf("chaos power overflow")
				}
				p += giant.Power
			}
			if power > math.MaxInt64-p {
				return nil, fmt.Errorf("chaos group power overflow")
			}
			power += p
			members = append(members, map[string]any{"playerId": rid, "attackPower": p, "cityWarEnergy": Get(r, Key(13005, 176050)), "hp": city["curHp"]})
		}
		sort.Slice(members, func(i, j int) bool {
			return members[i].(map[string]any)["playerId"].(int64) < members[j].(map[string]any)["playerId"].(int64)
		})
		if defense {
			return map[string]any{"memberList": members, "maxHp": city["maxHp"], "soldierHp": city["soldierHp"]}, nil
		}
		damage := int64(0)
		for rid, d := range history.Contributions[id] {
			if rid <= 0 || g.Members[rid] == "" || d < 0 || d%1000 != 0 || damage > math.MaxInt64-d {
				return nil, fmt.Errorf("invalid chaos group contribution")
			}
			damage += d
		}
		flag := int64(0)
		if u != nil {
			flag = u.Flag
		}
		// Local A=1000/B=0: glory equals actual committed damage. No promotion.
		rows = append(rows, map[string]any{"unionId": id, "unionName": city["unionName"], "serverId": city["serverId"], "flag": flag, "unionAttackPower": power, "militaryGlory": fmt.Sprint(damage), "rank": int64(0), "upType": int64(0), "damage": damage})
	}
	if defense {
		return nil, Deny("chaos defense city unavailable")
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].(map[string]any), rows[j].(map[string]any)
		if a["damage"] != b["damage"] {
			return a["damage"].(int64) > b["damage"].(int64)
		}
		return a["unionId"].(int64) < b["unionId"].(int64)
	})
	for i, row := range rows {
		m := row.(map[string]any)
		m["rank"] = int64(i + 1)
		delete(m, "damage")
	}
	return map[string]any{"tier": tier, "groupId": group, "unionList": rows}, nil
}
