package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

const chaosCityStateKey = "chaos-journey:city-hp:v1"

type ChaosCityState struct {
	Union, Group, BaseHP, Damage, Server int64
	Name                                 string
}
type ChaosCityStateBook struct {
	Period int64
	Cities map[int64]*ChaosCityState
}

// A local guard unit is assigned to each real frozen guild member. This is not
// a recovered production HP formula, and never invents a guild or a combat rank.
func (e *Engine) ChaosJourneyCityList(world, actor *storage.Role, activity, tier, group int64) (any, error) {
	if tier != 1 || group < 1 {
		return nil, Deny("chaos city group unavailable")
	}
	if _, err := e.ChaosJourneyCityInfo(world, actor, activity, 0); err != nil {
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
	period, _, _ := e.activityPeriod()
	book, err := readPrivate[*ChaosCityStateBook](world, chaosCityStateKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != period {
		book = &ChaosCityStateBook{Period: period, Cities: map[int64]*ChaosCityState{}}
	}
	if book.Cities == nil {
		book.Cities = map[int64]*ChaosCityState{}
	}
	ids := []int64{}
	for id, c := range roster.Guilds {
		if c != nil && c.Group == group {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, Deny("chaos city group unavailable")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rows := []any{}
	for _, id := range ids {
		c := roster.Guilds[id]
		state := book.Cities[id]
		if state == nil {
			g := unions.Guilds[id]
			if g == nil || len(c.Members) == 0 {
				continue
			}
			if len(c.Members) > 512 {
				return nil, Deny("chaos city roster too large")
			}
			state = &ChaosCityState{Union: id, Group: group, BaseHP: int64(len(c.Members)) * 1000, Name: g.Name, Server: 1}
			book.Cities[id] = state
		}
		if state.BaseHP < 0 || state.Damage < 0 {
			return nil, fmt.Errorf("invalid chaos city health state")
		}
		maximum := state.BaseHP + chaosCityConfig(c.Level).N("hpAdd")
		current := max(int64(0), maximum-state.Damage)
		name := state.Name
		if g := unions.Guilds[id]; g != nil {
			name = g.Name
		}
		rows = append(rows, map[string]any{"unionId": id, "unionName": name, "serverId": state.Server, "cityLevel": c.Level, "curHp": fmt.Sprint(current), "maxHp": fmt.Sprint(maximum), "soldierHp": "1000", "rank": 0, "ghostCity": false})
	}
	if err = writePrivate(world, chaosCityStateKey, book); err != nil {
		return nil, err
	}
	return map[string]any{"tier": tier, "groupId": group, "cityList": rows}, nil
}
