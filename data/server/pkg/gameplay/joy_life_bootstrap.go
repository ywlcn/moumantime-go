package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// Main is published only to naturally unlocked roles during the local activity window.
func (e *Engine) JoyLifeMain() any {
	start, end, show := e.activityPeriod()
	return map[string]any{"activityId": JoyLifeActivityID, "type": 220, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": end * 1000, "endShowTime": show * 1000, "settleEndTime": end * 1000, "name": "庆余江湖", "sort": 10, "round": 1}
}

func (e *Engine) JoyLifeDetail(actor *storage.Role) (any, error) {
	if !e.JoyLifePublished(actor) {
		return nil, Deny("joy life locked")
	}
	values := explorationParameters("JoyLife")
	_, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		values["XIUXIAN_PVP_IS_OPEN"] = "0"
	}
	keys := []string{}
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	params := []any{}
	for _, key := range keys {
		params = append(params, map[string]any{"param": key, "value": values[key]})
	}
	unique, err := json.Marshal(map[string]any{"joyLifePeriodConfigs": []any{map[string]any{"id": 1, "durationTime": 0}, map[string]any{"id": 2, "durationTime": 144}, map[string]any{"id": 3, "durationTime": 24}}})
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	out := map[string]any{"activityId": JoyLifeActivityID, "detailConfig": map[string]any{"md5": fmt.Sprintf("joy-life-bootstrap-%s-%d-%s", explorationCatalogVersion, start, values["XIUXIAN_PVP_IS_OPEN"]), "commonConfig": map[string]any{"mainConfig": e.JoyLifeMain(), "conditionConfig": []any{}, "mallConfig": []any{}, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": JoyLifeRankConfigs()}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": []any{}, "playerData": "{}"}
	if err := e.AppendCompletionShopDetail(actor, 814, out); err != nil {
		return nil, err
	}
	return e.DecorateExpandedActivityTasks(nil, actor, 814, out)
}

func (e *Engine) JoyLifeChatScope(actor *storage.Role, wire string) (string, error) {
	if Get(actor, Key(2004, 5150)) == 0 || Get(actor, 1061) <= 0 {
		return "", Deny("joy life chat locked")
	}
	start, _, show := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= show {
		return "", Deny("joy life chat outside period")
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return "", err
	}
	if p == nil || p.Period != start {
		return "", Deny("enter joy life before chatting")
	}
	sect := p.SectID
	if sect == 0 {
		sect = actor.ID%4 + 1
	}
	if sect < 1 || sect > 4 || wire != fmt.Sprintf("1004-%d,%d", JoyLifeActivityID, sect) {
		return "", Deny("joy life faction chat forbidden")
	}
	return fmt.Sprintf("\x00chat/joy-life/%d/%d/%d", Get(actor, 1061), start, sect), nil
}
