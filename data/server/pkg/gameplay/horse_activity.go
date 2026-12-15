package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

func (e *Engine) horseActivityWeek() (int64, int64, int64) {
	id, start, end := e.greatWeek()
	return id + 200000, start, end
}
func (e *Engine) horseActivityMain() any {
	id, start, end := e.horseActivityWeek()
	return map[string]any{"activityId": id, "type": 231, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start, "beginTime": start, "endTime": end, "endShowTime": end, "settleEndTime": end, "name": "赛马争锋赛", "sort": 3}
}
func (e *Engine) HorseActivityDaily(r *storage.Role) error {
	if id, _, _ := e.horseActivityWeek(); !e.rotationAllows(id) {
		return nil
	}
	if Get(r, Key(2004, 8008)) == 0 {
		return nil
	}
	id, _, _ := e.horseActivityWeek()
	if state(r)["horse:activity-week"] != id {
		state(r)["horse:activity-week"] = id
		state(r)["horse:activity-score"] = 0
	}
	day := (e.Sec() + 28800) / 86400
	if old, ok := state(r)["horse:activity-day"]; !ok || old < day {
		if n := Get(r, Key(13005, 168002)); n < 3 {
			if err := e.Grant(r, NewAward(), 168002, 3-n); err != nil {
				return err
			}
		}
		state(r)["horse:activity-day"] = day
	}
	r.Set(4302, id)
	return e.HorseTaskProject(r)
}
func (e *Engine) HorseActivityDetail(r *storage.Role) (any, error) {
	id, _, _ := e.horseActivityWeek()
	params := []any{}
	rewards, experience := []string{}, []string{}
	for _, n := range specialActivities.HorseEventRewards {
		rewards = append(rewards, fmt.Sprintf("168001=%d", n))
		experience = append(experience, fmt.Sprint(n))
	}
	for k, v := range map[string]string{"HORSEGO_ACT_COST": "168002=1", "HORSEGO_ACT_REWARD": strings.Join(rewards, "|"), "HORSEGO_ACT_FREE": "0", "HORSE_EXP": strings.Join(experience, "|"), "FUND_MASTER_PARAM": "0", "FUND_BEST_PARAM": "0"} {
		params = append(params, map[string]any{"param": k, "value": v})
	}
	return e.DecorateHorseTasks(r, map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": "horse-" + specialCatalogVersion, "commonConfig": map[string]any{"mainConfig": e.horseActivityMain(), "conditionConfig": []any{}, "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": []any{}}, "uniqueConfig": "{}"}, "conditionDataList": []any{}, "mallBuyCountList": []any{}, "playerData": "{}"})
}

func (e *Engine) HorseActivityRank(r *storage.Role, id, tid int64, status bool) (any, error) {
	current, _, _ := e.horseActivityWeek()
	if Get(r, Key(2004, 8008)) == 0 || id != current || tid != 1701 {
		return nil, Deny("activity rank unavailable")
	}
	value := state(r)["horse:activity-score"]
	list := []any{}
	rank := int64(0)
	if value > 0 {
		rank = 1
		list = append(list, map[string]any{"id": r.ID, "rank": rank, "score": value, "param": "0000"})
	}
	if status {
		return map[string]any{"myRank": rank, "reward": true}, nil
	} // This local activity offers match prizes, no rank prize.
	return map[string]any{"list": list, "myRank": rank, "myValue": value}, nil
}
func (e *Engine) HorseActivity(r *storage.Role, op string, args map[string]int64) (any, []HorsePush, error) {
	if Get(r, Key(2004, 8006)) == 0 {
		return nil, nil, Deny("horse activity locked")
	}
	if (op != "useVipRefresh" || args["activityId"] != 0) && Get(r, Key(2004, 8008)) == 0 {
		return nil, nil, Deny("horse activity locked")
	}
	if err := e.HorseActivityDaily(r); err != nil {
		return nil, nil, err
	}
	current, _, _ := e.horseActivityWeek()
	m, err := readPrivate[HorseMatch](r, "horse:match")
	if err != nil {
		return nil, nil, err
	}
	if op == "enter" || op == "beginMatch" {
		if args["activityId"] != current {
			return nil, nil, Deny("horse activity expired")
		}
		if op == "enter" {
			return map[string]any{}, nil, nil
		}
		if m.ID != 0 && !m.Claimed && e.Sec()*1000-m.Created < 600000 {
			if m.Activity != current {
				return nil, nil, Deny("finish current race first")
			}
			return map[string]any{"code": 1, "msg": m.ID}, nil, nil
		}
		if err := Spend(r, 168002, 1); err != nil {
			return nil, nil, err
		}
		match, err := e.HorseNew(r, -1)
		if err != nil {
			return nil, nil, err
		}
		match.Activity = current
		r.Set(11302, 0)
		r.Set(12302, 0)
		r.Set(2302, match.ID)
		r.Set(3302, match.Created)
		if err := writePrivate(r, "horse:match", match); err != nil {
			return nil, nil, err
		}
		return map[string]any{"code": 0, "msg": match.ID}, []HorsePush{{5174101, match}}, nil
	}
	if m.ID == 0 || m.ID != args["matchId"] || m.Activity != args["activityId"] {
		return nil, nil, Deny("race does not belong to this activity")
	}
	if op == "confirm" {
		if m.Multi != -1 {
			return nil, nil, Deny("not an activity race")
		}
		return map[string]any{}, nil, nil
	}
	if op == "getMatchReward" {
		if m.Multi != -1 {
			return nil, nil, Deny("not an activity race")
		}
		round := args["roundIndex"]
		if round < 0 || round > 2 || len(m.Result[round]) != 4 {
			return nil, nil, Deny("race round incomplete")
		}
		if round < 2 || m.Claimed {
			return NewAward(), nil, nil
		}
		a, err := e.HorseReward(r, &m)
		return a, nil, err
	}
	if op == "useVipRefresh" {
		e.horseAdvance(&m)
		if args["roundIndex"] != m.Round || !m.Started || m.Finished {
			return nil, nil, Deny("skill refresh unavailable")
		}
		// Explicit local rule: one free refresh per player per round, no paid VIP grant.
		key := fmt.Sprintf("horse:refresh:%d", m.Round)
		playerKey := fmt.Sprintf("%d:%d", r.ID, m.Round)
		if state(r)[key] == m.ID || m.Refreshes[playerKey] {
			return nil, nil, Deny("skill refresh already used")
		}
		for _, p := range m.Players {
			if p.PlayerID == r.ID {
				for i := range p.Slots {
					p.Slots[i] = (m.ID+m.Round+int64(i))%5 + 1
				}
				state(r)[key] = m.ID
				if m.Refreshes == nil {
					m.Refreshes = map[string]bool{}
				}
				m.Refreshes[playerKey] = true
				if err := writePrivate(r, "horse:match", &m); err != nil {
					return nil, nil, err
				}
				return map[string]any{}, []HorsePush{{5174002, p.Slots}}, nil
			}
		}
	}
	return nil, nil, Deny("unknown horse activity operation")
}
