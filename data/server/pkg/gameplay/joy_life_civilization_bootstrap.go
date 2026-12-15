package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

// Main is published only to naturally unlocked roles during the local activity window.
func (e *Engine) JoyLifeCivilMain() any {
	start, end, show := e.activityPeriod()
	return map[string]any{"activityId": JoyLifeCivilizationActivityID, "type": 263, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": end * 1000, "endShowTime": show * 1000, "settleEndTime": end * 1000, "name": "文明", "sort": 11, "round": 1}
}

func (e *Engine) JoyLifeCivilDetail(actor *storage.Role) (any, error) {
	if !e.JoyLifePublished(actor) {
		return nil, Deny("joy life locked")
	}
	values := explorationParameters("JoyCivil")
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
	mall, counts, err := e.joyCivilShopDetail(actor)
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	return e.DecorateExpandedActivityTasks(nil, actor, 816, map[string]any{"activityId": JoyLifeCivilizationActivityID, "detailConfig": map[string]any{"md5": fmt.Sprintf("joy-civil-%s-%d-%s", specialCatalogVersion+explorationCatalogVersion, start, values["XIUXIAN_PVP_IS_OPEN"]), "commonConfig": map[string]any{"mainConfig": e.JoyLifeCivilMain(), "conditionConfig": []any{}, "mallConfig": mall, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": joyCivilRankConfigs()}, "uniqueConfig": string(unique)}, "conditionDataList": []any{}, "mallBuyCountList": counts, "playerData": "{}"})
}

func (e *Engine) JoyLifeCivilChatScope(actor *storage.Role, wire string) (string, error) {
	if Get(actor, Key(2004, 5150)) == 0 || Get(actor, 1061) <= 0 {
		return "", Deny("joy life chat locked")
	}
	start, _, show := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= show {
		return "", Deny("joy life chat outside period")
	}
	p, err := readPrivate[*JoyLifeCivilization](actor, joyCivilKey(816))
	if err != nil {
		return "", err
	}
	if p == nil || p.Period != start || p.ActivityID != 816 || p.Kind != 263 {
		return "", Deny("enter joy life before chatting")
	}
	selected, er := readPrivate[int64](actor, "joy-life:civilization:selected")
	if er != nil {
		return "", er
	}
	if selected != 816 || Get(actor, 16180) != 816 {
		return "", Deny("civilization not current")
	}
	if wire == "3-816" {
		return fmt.Sprintf("\x00chat/joy-civil/816/activity/%d/%d", Get(actor, 1061), start), nil
	}
	sect := p.SectID
	if sect == 0 {
		sect = actor.ID%4 + 101
	}
	if sect < 101 || sect > 104 || wire != fmt.Sprintf("1004-%d,%d", JoyLifeCivilizationActivityID, sect) {
		return "", Deny("joy life faction chat forbidden")
	}
	return fmt.Sprintf("\x00chat/joy-civil/816/%d/%d/%d", Get(actor, 1061), start, sect), nil
}
