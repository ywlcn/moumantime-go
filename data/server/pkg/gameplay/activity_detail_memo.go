package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sync"
)

// Activity detail configuration is the same for a given week and the few
// role fields baked into it. Progress is filled in on every request.
type activityConfigMemo struct {
	mu    sync.Mutex
	items map[string]map[string]any
}

var activityConfigs = activityConfigMemo{items: map[string]map[string]any{}}

func memoizableActivity(id int64) bool {
	if !GenericActivityKnown(id) {
		return false
	}
	switch id {
	case 817, JoyLifeCivilizationActivityID, SkyBattleActivityID:
		return false
	default:
		return true
	}
}

func (e *Engine) activityConfigMemoKey(r *storage.Role, id int64) string {
	start, _, _ := e.activityPeriod()
	return fmt.Sprintf("%d:%d:%d:%d", id, start, Get(r, 1325), Get(r, 13323))
}

func (e *Engine) rememberActivityConfig(r *storage.Role, id int64, detail any) {
	if !memoizableActivity(id) {
		return
	}
	row, ok := detail.(map[string]any)
	if !ok {
		return
	}
	cfg, ok := row["detailConfig"].(map[string]any)
	if !ok || cfg["md5"] == nil {
		return
	}
	cloned, ok := cloneActivityValue(cfg).(map[string]any)
	if !ok {
		return
	}
	key := e.activityConfigMemoKey(r, id)
	activityConfigs.mu.Lock()
	activityConfigs.items[key] = cloned
	activityConfigs.mu.Unlock()
}

func (e *Engine) memoizedActivityDetail(r *storage.Role, id int64) (any, bool) {
	if !memoizableActivity(id) {
		return nil, false
	}
	key := e.activityConfigMemoKey(r, id)
	activityConfigs.mu.Lock()
	cfg := activityConfigs.items[key]
	activityConfigs.mu.Unlock()
	if cfg == nil {
		return nil, false
	}
	d, err := e.genericDefinition(r, id)
	if err != nil {
		return nil, false
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, false
	}
	data := e.genericConditionData(r, d, p)
	counts := make([]any, 0, len(d.Mall))
	for _, offer := range d.Mall {
		counts = append(counts, map[string]any{"mallId": offer.ID, "count": p.Buys[e.offerKey(offer)]})
	}
	player, err := e.memoPlayerData(r, d, p)
	if err != nil {
		return nil, false
	}
	if d.ID == 847 || d.ID == 868 || d.ID == 864 {
		_, extra, err := e.ExpandedActivityTaskConditions(nil, r, d.ID)
		if err != nil {
			return nil, false
		}
		kept := make([]any, 0, len(data))
		for _, raw := range data {
			row := raw.(map[string]any)
			cid := int64(0)
			switch v := row["conditionId"].(type) {
			case int64:
				cid = v
			case int:
				cid = int64(v)
			}
			if !ExpandedActivityTaskID(d.ID, cid) {
				kept = append(kept, raw)
			}
		}
		data = append(kept, extra...)
	}
	return map[string]any{"activityId": id, "detailConfig": cfg, "conditionDataList": data, "mallBuyCountList": counts, "playerData": player}, true
}

func (e *Engine) memoPlayerData(r *storage.Role, d ActivityDefinition, p *ActivityProgress) (string, error) {
	switch d.ID {
	case 848:
		state, err := e.huntingState(r)
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(huntingView(state))
		return string(raw), err
	case 845:
		view, err := e.KyotoView(r)
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(view)
		return string(raw), err
	case 846:
		state, err := e.rabbitState(r)
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(rabbitView(state))
		return string(raw), err
	case 866:
		cached, err := readPrivate[map[string]any](r, "fourSea:local-view:866")
		if err != nil {
			return "", err
		}
		if cached == nil {
			cached = map[string]any{"userId": r.ID, "regionId": 1, "blood": 0, "totalBlood": 0, "fightValue": 0, "integral": 0, "iceSoul": 0, "boatId": 1, "eventDoingInfo": map[string]any{"eventId": 0}, "signInfo": nil, "teamId": 0, "teamInfo": nil, "lastLeaveTeam": 0, "mallInfo": []any{}, "applyJoinTeamIdList": []any{}}
		}
		raw, err := json.Marshal(cached)
		return string(raw), err
	case FreeWeekCardActivityID:
		return weekCardPlayerData(e, d, p)
	default:
		return genericPlayerData(e, d, p), nil
	}
}

func genericPlayerData(e *Engine, d ActivityDefinition, p *ActivityProgress) string {
	triggers := []any{}
	for _, offer := range d.Mall {
		if end := p.Trigger[offer.Trigger]; offer.Trigger > 0 && end > 0 {
			triggers = append(triggers, map[string]any{"conditionId": offer.Trigger, "endTime": end * 1000, "triggerMallId": []int64{offer.ID}})
		}
	}
	selections := []any{}
	for _, offer := range d.Mall {
		items := []any{}
		for i, v := range p.Options["mall:"+fmt.Sprint(offer.ID)] {
			if v < 0 {
				continue
			}
			if offer.RechargeID > 0 {
				if i >= len(offer.Rewards) || len(offer.Rewards[i]) < 2 {
					continue
				}
				items = append(items, map[string]any{"index": i - 1, "selectIndex": v})
				continue
			}
			items = append(items, map[string]any{"index": i, "selectIndex": v})
		}
		selections = append(selections, map[string]any{"mallId": offer.ID, "selectItem": items})
	}
	raw, _ := json.Marshal(map[string]any{"triggerGiftDataMsg": triggers, "mallSelectItemsMsg": selections, "replaceIndex": p.Replacement})
	return string(raw)
}

func weekCardPlayerData(e *Engine, d ActivityDefinition, p *ActivityProgress) (string, error) {
	target := int64(2147483647)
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
	raw, err := json.Marshal(map[string]any{"nextResetTime": reset * 1000, "xyFundPlayerDataMsg": map[string]any{"progressTarget": target, "progressValue": p.Progress[1], "reward": reward, "serverRound": 1, "buyTimesServerRound": 1, "dailyRound": 1, "signRound": 1}})
	return string(raw), err
}

func cloneActivityValue(value any) any {
	switch item := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(item))
		for key, child := range item {
			out[key] = cloneActivityValue(child)
		}
		return out
	case []any:
		out := make([]any, len(item))
		for i, child := range item {
			out[i] = cloneActivityValue(child)
		}
		return out
	default:
		return value
	}
}
