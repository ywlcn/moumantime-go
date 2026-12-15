package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

const FreeWeekCardActivityID int64 = 810

// This is a local free event, never a receipt or paid card entitlement.
func WeekCardActivityDefinition() ActivityDefinition {
	return activityDefinitionByID(FreeWeekCardActivityID)
}

func WeekCardPrepare(d ActivityDefinition, p *ActivityProgress) {
	if d.ID != FreeWeekCardActivityID {
		return
	}
	var count int64
	for key, n := range p.Buys {
		if key == "2" || key == "3" || key == "4" || strings.HasPrefix(key, "1:") {
			count += n
		}
	}
	for _, c := range d.Conditions {
		if c.Type == 15 {
			p.Progress[c.ID] = count
		}
	}
}

func ProjectWeekCardActivity(r *storage.Role, d ActivityDefinition) {
	if d.ID == FreeWeekCardActivityID && (Get(r, 31063) == 0 || Get(r, 31063) == d.ID) {
		r.Set(31063, d.ID)
	}
}

func WeekCardCommandAllowed(id int64, op string) error {
	if id == FreeWeekCardActivityID && op != "buyMall" {
		return Deny("free weekly milestone uses weekCardRoundReward")
	}
	return nil
}

// Decorate the shared activity detail with the original TimeRewardActivity shape.
func (e *Engine) DecorateWeekCardActivity(d ActivityDefinition, p *ActivityProgress, detail map[string]any) error {
	if d.ID != FreeWeekCardActivityID {
		return nil
	}
	WeekCardPrepare(d, p)
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	detail["detailConfig"].(map[string]any)["md5"] = fmt.Sprintf("time-reward-v2-%d", p.Period)
	for _, raw := range common["conditionConfig"].([]any) {
		c := raw.(map[string]any)
		switch c["type"].(int64) {
		case 16:
			c["title"] = "签到第{0}天"
		case 26:
			c["title"] = "天赐积分达到{0}"
		case 37:
			c["desc"] = "今日挑战泰山{0}次"
			c["jumpId"] = 222
			c["refresh"] = 1
		}
	}
	for _, raw := range common["mallConfig"].([]any) {
		mall := raw.(map[string]any)
		temp := mall["mallTempMsg"].(map[string]any)
		id := temp["id"].(int64)
		temp["param"] = "0|0|1|0"
		temp["name"] = fmt.Sprintf("每周免费礼包%d", id-1)
		if id == 1 {
			temp["param"] = "0|0|2|0"
			temp["name"] = "每日免费礼包"
		}
		if id == 5 {
			temp["param"] = "0|0|3|0"
			temp["name"] = "签到奖励免费解锁"
		}
		if id == 6 {
			temp["param"] = "0|0|0|0"
			temp["name"] = "天赐奖励免费解锁"
		}
	}
	var target int64 = 2147483647 // Exhausted marker: every displayed tier is finished; no red dot.
	reward := "101000=20;"
	for _, c := range d.Conditions {
		if c.Type != 15 {
			continue
		}
		if !p.Claim[objectiveKey(c.ID, 0)] {
			target, reward = c.Target, prizeString(c.Normal)
			break
		}
	}
	_, _, reset := e.activityPeriod()
	player, err := json.Marshal(map[string]any{"nextResetTime": reset * 1000, "xyFundPlayerDataMsg": map[string]any{"progressTarget": target, "progressValue": p.Progress[1], "reward": reward, "serverRound": 1, "buyTimesServerRound": 1, "dailyRound": 1, "signRound": 1}})
	if err != nil {
		return err
	}
	detail["playerData"] = string(player)
	return nil
}

func (e *Engine) ClaimWeekCardRound(r *storage.Role, id int64) (any, error) {
	if id != FreeWeekCardActivityID || Get(r, 31063) != id {
		return nil, Deny("unknown weekly reward activity")
	}
	d, err := e.genericDefinition(r, id)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	WeekCardPrepare(d, p)
	for _, c := range d.Conditions {
		if c.Type != 15 {
			continue
		}
		key := objectiveKey(c.ID, 0)
		if p.Claim[key] {
			continue
		}
		if p.Progress[c.ID] < c.Target {
			return nil, Deny("free weekly milestone incomplete")
		}
		a := NewAward()
		if err = e.grantActivitySlots(r, a, c.Normal, nil, 1); err != nil {
			return nil, err
		}
		p.Claim[key] = true
		if err = saveActivityProgress(r, id, p); err != nil {
			return nil, err
		}
		return map[string]any{"reward": a}, nil
	}
	return nil, Deny("all free weekly milestones already claimed")
}
