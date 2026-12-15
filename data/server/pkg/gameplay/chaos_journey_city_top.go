package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) ChaosCityTopAccounts(world, actor *storage.Role, activity int64) ([]string, error) {
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	if info["tier"].(int64) != 1 {
		return nil, Deny("chaos top participants unavailable")
	}
	return e.ChaosCityRosterAccounts(world, actor, activity, 1, info["groupId"].(int64), false)
}

// Local strategy preview: one strongest current member from each other actual
// frozen guild in the same group. This reader never summons or pays a reward.
func (e *Engine) ChaosCityTopInfo(world, actor *storage.Role, roles map[string]*storage.Role, activity int64) (any, error) {
	if _, err := e.ChaosCityTopAccounts(world, actor, activity); err != nil {
		return nil, err
	}
	v, err := e.ChaosJourneyCityInfo(world, actor, activity, 0)
	if err != nil {
		return nil, err
	}
	info := v.(map[string]any)
	roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	rows := []any{}
	for id, g := range roster.Guilds {
		if g == nil || g.Group != info["groupId"].(int64) || id == info["myUnionId"].(int64) {
			continue
		}
		u := unions.Guilds[id]
		if u == nil {
			continue
		}
		best, bestPower := int64(0), int64(0)
		for rid, account := range g.Members {
			if u.Members[rid].Account != account {
				continue
			}
			r := roles[account]
			if r == nil || r.ID != rid || r.Account != account {
				return nil, Deny("chaos top member unavailable")
			}
			team, er := e.FormationBattleTeam(r, 1)
			if er != nil {
				return nil, er
			}
			power := int64(0)
			for _, giant := range team.Giants {
				if giant.Power < 0 || power > math.MaxInt64-giant.Power {
					return nil, fmt.Errorf("chaos top power overflow")
				}
				power += giant.Power
			}
			if best == 0 || power > bestPower || power == bestPower && rid < best {
				best, bestPower = rid, power
			}
		}
		if best > 0 {
			rows = append(rows, map[string]any{"roleId": best, "unionId": id, "fightValue": fmt.Sprint(bestPower)})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].(map[string]any)["unionId"].(int64) < rows[j].(map[string]any)["unionId"].(int64)
	})
	return map[string]any{"topOneInfoList": rows}, nil
}
