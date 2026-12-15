package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const (
	worldDailyReward  int64 = 20
	worldWeeklyReward int64 = 100
	worldSeasonReward int64 = 200 // Extra weekly reward for the supreme group (6).
)

// Rewards are settled on the next successful role transaction. The period
// marker, participation and currency share the same durable commit. Local
// ranking contains this role only; configured NPCs are combat opponents.
func (e *Engine) worldSettle(r *storage.Role, day int64) error {
	periods := []struct {
		name   string
		id     int64
		reward int64
	}{
		{"daily", day, worldDailyReward},
		// Unix epoch was Thursday; shift three days for Monday UTC+8 weeks.
		{"weekly", (day + 3) / 7, worldWeeklyReward},
		{"season", day / 14, 0},
	}
	for _, p := range periods {
		key := "world:settlement:" + p.name
		last, exists := state(r)[key]
		if exists && last >= p.id {
			continue
		}
		participated := "world:participated:" + p.name
		if exists && state(r)[participated] != 0 {
			reward := p.reward
			if p.name == "weekly" && worldGroup(r) == 6 {
				reward += worldSeasonReward
			}
			if err := e.Grant(r, NewAward(), 101000, reward); err != nil {
				return err
			}
			state(r)["world:last-reward:"+p.name] = reward
			state(r)["world:last-period:"+p.name] = last
		}
		if p.name == "season" && exists {
			group := worldGroup(r)
			state(r)["world:last-group"] = group
			state(r)["world:last-rank"] = 0
			if state(r)[participated] != 0 && state(r)["world:score"] > 0 {
				state(r)["world:last-rank"] = 1
				switch group {
				case 1, 2, 3:
					group++
				case 4:
					group = 6
				}
			}
			state(r)["world:group"] = group
			state(r)["world:last-score"] = state(r)["world:score"]
			state(r)["world:score"] = 0
			for army := 1; army <= 4; army++ {
				state(r)[fmt.Sprintf("world:army-score:%d", army)] = 0
			}
		}
		state(r)[participated] = 0
		state(r)[key] = p.id
	}
	return nil
}

func worldGroup(r *storage.Role) int64 {
	group := state(r)["world:group"]
	if group == 2 || group == 3 || group == 4 || group == 6 {
		return group
	}
	return 1
}

// Rank rows follow the actual world-conflict consumer: id/score/param,
// rather than the roleId/value fields used by other ranking screens.
func (e *Engine) WorldRank(r *storage.Role, tid, count int64) (any, error) {
	if Get(r, Key(2004, 6010)) == 0 || tid < 1401 || tid > 1406 || count < 1 || count > 100 {
		return nil, Deny("invalid world rank scope")
	}
	value := state(r)["world:score"]
	if tid >= 1403 {
		value = state(r)[fmt.Sprintf("world:army-score:%d", tid-1402)]
	}
	list, rank := []any{}, int64(0)
	if value > 0 {
		rank = 1
		list = append(list, map[string]any{"id": r.ID, "rank": rank, "score": value, "param": "0000"})
	}
	return map[string]any{"list": list, "myRank": rank, "myValue": value}, nil
}
