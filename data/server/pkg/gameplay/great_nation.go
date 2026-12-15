package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Local activity settlement: earned gameplay points versus a 100-point robot.
// No payment event is fabricated, and no client-supplied score is accepted.
func (e *Engine) GreatDaily(r *storage.Role) {
	if Get(r, Key(2004, 8019)) == 0 {
		return
	}
	day := (e.Sec() + 28800) / 86400
	old, exists := state(r)["great:day"]
	if exists && old >= day {
		if old == day && !e.greatOpen() {
			e.settleGreatDay(r, day)
		}
		return
	}
	if exists {
		e.settleGreatDay(r, old)
	}
	state(r)["great:day"] = day
	r.Set(2323, 0)
	r.Set(4323, e.Sec())
	r.Set(13323, max(1, Get(r, 1007)))
	r.Set(14323, 1)
	for _, task := range e.Config.Tables["GreatNationTask"] {
		r.Set(Key(1323, task.N("tid")), 0)
		r.Set(Key(12323, task.N("tid")), 0)
	}
	for _, lib := range []int64{305, 306, 307} {
		r.Set(Key(28010, lib), 1)
		for _, task := range e.Config.Tables["ComTask"] {
			if task.N("lib") == lib && Get(r, Key(27010, task.N("tid"))) == 0 {
				r.Set(Key(27010, task.N("tid")), 1)
				r.Set(Key(26010, task.N("tid")), 0)
			}
		}
	}
	if !e.greatOpen() {
		e.settleGreatDay(r, day)
	}
}

func (e *Engine) settleGreatDay(r *storage.Role, day int64) {
	if previous, ok := state(r)["great:settled-day"]; ok && previous >= day {
		return
	}
	week := day - (day+3)%7
	state(r)[fmt.Sprintf("great:history-week:%d", (day+3)%7+1)] = week
	state(r)[fmt.Sprintf("great:history-score:%d", (day+3)%7+1)] = Get(r, 2323)
	if Get(r, 2323) >= 100 {
		r.Set(7323, Get(r, 7323)+1)
		if previous, ok := state(r)["great:settled-day"]; ok && previous == day-1 {
			r.Set(8323, Get(r, 8323)+1)
		} else {
			r.Set(8323, 1)
		}
		r.Set(10323, max(Get(r, 10323), Get(r, 8323)))
		r.Set(11323, 1)
	} else {
		r.Set(8323, 0)
		r.Set(11323, 2)
	}
	r.Set(3323, day*86400-28800+22*3600)
	state(r)["great:settled-day"] = day
}
func (e *Engine) greatWeek() (id, start, end int64) {
	day := (e.Sec() + 28800) / 86400
	monday := day - (day+3)%7
	return 26000 + monday/7, (monday*86400 - 28800) * 1000, ((monday+7)*86400 - 28800) * 1000
}
func (e *Engine) greatOpen() bool { return (e.Sec()+28800)%86400 < 22*3600 }

// ActivityProgressSnapshot keeps the handful of counters ObserveActivities
// diffs. Copying every attribute on each request was most of the allocator traffic.
func (e *Engine) ActivityProgressSnapshot(r *storage.Role) map[string]any {
	if r == nil {
		return nil
	}
	snap := make(map[string]any, 64)
	for key, value := range r.Attributes {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || gameconfig.Number(value) == 0 {
			continue
		}
		switch id % 100000 {
		case 1015, 10036, 9093, 5020, 2023, 1012, 6005:
			snap[key] = value
		case 2005:
			if id == Key(2005, 110005) {
				snap[key] = value
			}
		}
	}
	return snap
}

func (e *Engine) ObserveActivities(r *storage.Role, before map[string]any) error {
	if Get(r, Key(2004, 8019)) == 0 || !e.greatOpen() {
		return nil
	}
	if id, _, _ := e.greatWeek(); !e.rotationAllows(id) {
		return nil
	}
	old := &storage.Role{Attributes: before}
	delta := func(key int64) int64 { return max(0, Get(r, key)-Get(old, key)) }
	weekDay := ((e.Sec()+28800)/86400+3)%7 + 1
	for _, t := range e.Config.Tables["GreatNationTask"] {
		if t.N("round") != 1 || t.N("day") != weekDay {
			continue
		}
		var n int64
		switch t.N("behaviorType") {
		case 10:
			// Only fulfilled recharge raises RechargePrice.vip_exp; receipt replay does not.
			n = delta(1015)
		case 138:
			for _, m := range e.Config.Tables["Mate"] {
				n += delta(Key(2023, m.N("tid")))
			}
		case 37:
			n = delta(10036)
		case 39:
			n = delta(9093)
		case 113:
			n = delta(Key(2005, 110005))
		case 114:
			n = delta(Key(6005, t.N("itemId")))
		case 46:
			// Only production that actually settled on the role is counted.
			if Get(old, 5020) > 0 {
				n = delta(5020)
			}
		case 53:
			for _, tech := range e.Config.Tables["Tech"] {
				if Get(old, Key(1012, tech.N("tid"))) == 0 && Get(r, Key(1012, tech.N("tid"))) > 0 {
					n += tech.N("dev_time")
				}
			}
		}
		if n <= 0 {
			continue
		}
		if err := e.addGreatNationProgress(r, t, n); err != nil {
			return err
		}
	}
	return nil
}

// ObserveMateCharm credits only the mate-gift great-nation task for one mate.
func (e *Engine) ObserveMateCharm(r *storage.Role, mateID, oldCharm int64) error {
	if Get(r, Key(2004, 8019)) == 0 || !e.greatOpen() || mateID == 0 {
		return nil
	}
	n := Get(r, Key(2023, mateID)) - oldCharm
	if n <= 0 {
		return nil
	}
	weekDay := ((e.Sec()+28800)/86400+3)%7 + 1
	for _, t := range e.Config.Tables["GreatNationTask"] {
		if t.N("round") != 1 || t.N("day") != weekDay || t.N("behaviorType") != 138 {
			continue
		}
		if err := e.addGreatNationProgress(r, t, n); err != nil {
			return err
		}
	}
	return nil
}

// ObserveProductionSettle credits only the production clock task. Wallet ticks
// must not rebuild the full before-attribute map used by ObserveActivities.
func (e *Engine) ObserveProductionSettle(r *storage.Role, old5020 int64) error {
	if Get(r, Key(2004, 8019)) == 0 || !e.greatOpen() || old5020 <= 0 {
		return nil
	}
	n := Get(r, 5020) - old5020
	if n <= 0 {
		return nil
	}
	weekDay := ((e.Sec()+28800)/86400+3)%7 + 1
	for _, t := range e.Config.Tables["GreatNationTask"] {
		if t.N("round") != 1 || t.N("day") != weekDay || t.N("behaviorType") != 46 {
			continue
		}
		if err := e.addGreatNationProgress(r, t, n); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) addGreatNationProgress(r *storage.Role, t gameconfig.Row, n int64) error {
	id := t.N("tid")
	previous := Get(r, Key(1323, id))
	next := previous + n
	unit := max(1, t.N("params"))
	if t.N("behaviorType") == 46 {
		unit *= 60
	}
	points := (next/unit - previous/unit) * t.N("scoreNum")
	if next > 9e14 || points > 9e14 || Get(r, 2323) > 9e14-points {
		return Deny("activity score exceeds limit")
	}
	r.Set(Key(1323, id), next)
	r.Set(Key(12323, id), Get(r, Key(12323, id))+points)
	r.Set(2323, Get(r, 2323)+points)
	return nil
}
func (e *Engine) ActivityMain(r *storage.Role) []any {
	list := e.GenericActivityMain(r)
	if Get(r, Key(2004, 8022)) > 0 {
		list = append(list, e.ChaosJourneyMain(r))
	}
	if e.SkyBattlePublished(r) {
		list = append(list, e.SkyBattleMain())
	}
	if e.JoyLifePublished(r) {
		list = append(list, e.JoyLifeMain(), e.JoyLifeCivilMain(), e.JoyLifeSkyMain(r))
	}
	if Get(r, Key(2004, 5038)) > 0 {
		list = append(list, e.YanFireMain())
	}
	if Get(r, Key(2004, 1034)) > 0 {
		list = append(list, e.SixCampMain(), e.SixCampPeakMain())
	}
	for _, id := range []int64{859, 860, 861} {
		p, _ := SixCampVariant(id)
		if Get(r, Key(2004, p.Module)) > 0 {
			list = append(list, e.SixCampVariantMain(id))
		}
	}
	if Get(r, Key(2004, 975)) > 0 {
		list = append(list, e.PetFightMain())
	}
	for _, id := range []int64{FreeAdGiftID, FreeAdWatchID} {
		if Get(r, Key(2004, freeAdUnlock(id))) > 0 {
			list = append(list, e.freeAdMain(id))
		}
	}
	if Get(r, Key(2004, 1005)) != 0 {
		list = append(list, e.inviteMain(), e.firstRechargeMain())
	}
	if Get(r, Key(2004, 8008)) > 0 {
		list = append(list, e.horseActivityMain())
	}
	if Get(r, Key(2004, 5065)) > 0 {
		list = append(list, e.bowlMain())
	}
	if Get(r, Key(2004, 8019)) == 0 {
		return e.availableActivityMains(list)
	}
	id, start, end := e.greatWeek()
	return e.availableActivityMains(append([]any{map[string]any{"activityId": id, "type": 266, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start, "beginTime": start, "endTime": end, "endShowTime": end, "settleEndTime": end, "name": "大国建设", "sort": 1}}, list...))
}
func (e *Engine) greatConditions(r *storage.Role) ([]any, []any) {
	id, _, _ := e.greatWeek()
	configs, data := []any{}, []any{}
	current := ((e.Sec()+28800)/86400+3)%7 + 1
	for day := int64(1); day <= 7; day++ {
		for _, rule := range specialActivities.GreatNation {
			condition := day*100 + rule.ID
			threshold := rule.Threshold
			configs = append(configs, map[string]any{"activityId": id, "conditionId": condition, "type": 500, "title": "建设目标", "desc": "积累建设积分 {0}", "param": []string{fmt.Sprint(threshold)}, "rewards": conditionPrizeString(activityTaskThemeSlots(id, condition, rule.Rewards)), "masterRewards": "", "extendParam": "", "extendParam2": fmt.Sprintf("%d|%d|0|0-22|%d", day, day, max(1, Get(r, 13323))), "jumpId": 0, "group": day, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
			value := int64(0)
			if day == current {
				value = Get(r, 2323)
			}
			got := state(r)[fmt.Sprintf("great:claim:%d", condition)] == id
			data = append(data, map[string]any{"conditionId": condition, "value": fmt.Sprint(value), "getReward": got, "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
		}
	}
	return configs, data
}
func (e *Engine) ActivityDetail(r *storage.Role, id int64) (any, error) {
	if row, ok := e.memoizedActivityDetail(r, id); ok {
		return row, nil
	}
	detail, err := stampedActivityDetail(e.activityDetailUnstamped(r, id))
	if err != nil {
		return nil, err
	}
	e.rememberActivityConfig(r, id, detail)
	return detail, nil
}

func (e *Engine) activityDetailUnstamped(r *storage.Role, id int64) (any, error) {
	if e.ActivityClosed(id) || !e.rotationAllows(id) {
		return nil, Deny("activity closed")
	}
	if id == FirstRechargeActivityID {
		return e.firstRechargePayload(r)
	}
	if id == 820 {
		return e.UnionAreaWarDetail(r)
	}
	if id == 819 {
		return e.WonderlandDetail(r)
	}
	if id == 817 {
		return e.JoyLifeSkyDetail(r)
	}
	if id == 818 {
		return e.ChaosJourneyDetail(r)
	}
	if id == 816 {
		return e.JoyLifeCivilDetail(r)
	}
	if _, ok := SixCampVariant(id); ok {
		return e.SixCampVariantDetail(r, id)
	}
	if id == SixCampPeakActivityID {
		return e.SixCampPeakDetail(r)
	}
	if id == JoyLifeActivityID {
		return e.JoyLifeDetail(r)
	}
	if id == 813 {
		return e.YanFireDetail(r)
	}
	if id == SixCampActivityID {
		return e.SixCampDetail(r, id)
	}
	if id == PetFightActivityID {
		return e.PetFightDetail(r)
	}
	if id == 867 {
		return e.TeamWestLandLocalDetail(r)
	}
	if GenericActivityKnown(id) {
		return e.GenericActivityDetail(r, id)
	}
	if freeAdUnlock(id) != 0 {
		return e.FreeAdDetail(r, id)
	}
	if id == InviteActivityID {
		if Get(r, Key(2004, 1005)) == 0 {
			return nil, Deny("invitation activity locked")
		}
		return e.inviteDetail(r), nil
	}
	if horse, _, _ := e.horseActivityWeek(); id == horse && Get(r, Key(2004, 8008)) > 0 {
		return e.HorseActivityDetail(r)
	}
	if bowl, _, _ := e.bowlWeek(); id == bowl && Get(r, Key(2004, 5065)) > 0 {
		return e.BowlDetail(r)
	}
	current, _, _ := e.greatWeek()
	if Get(r, Key(2004, 8019)) == 0 || id != current {
		return nil, Deny("activity expired or locked")
	}
	conditions, data := e.greatConditions(r)
	tasks := []any{}
	for _, row := range e.Config.Tables["GreatNationTask"] {
		if row.N("round") == 1 {
			t := gameconfig.Row{}
			for k, v := range row {
				t[k] = v
			}
			t["id"] = row.N("tid")
			tasks = append(tasks, t)
		}
	}
	unique, err := json.Marshal(map[string]any{"task": tasks})
	if err != nil {
		return nil, err
	}
	common := map[string]any{"mainConfig": e.ActivityMain(r)[0], "conditionConfig": conditions, "mallConfig": []any{}, "paramConfig": []any{map[string]any{"param": "GREATNATION_POINT_ITEM", "value": "101000"}, map[string]any{"param": "GREATNATION_SHOW_POINT", "value": "1"}}, "lotteryConfig": []any{}, "rankConfig": []any{}}
	return map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": fmt.Sprintf("great-catalog-%s-%d-%d", specialCatalogVersion, id, Get(r, 13323)), "commonConfig": common, "uniqueConfig": string(unique)}, "conditionDataList": data, "mallBuyCountList": []any{}, "playerData": "{}"}, nil
}
func (e *Engine) ActivityClaim(r *storage.Role, id int64, ids []int64) (*Award, error) {
	if e.ActivityClosed(id) || !e.rotationAllows(id) {
		return nil, Deny("activity closed")
	}
	if id == FirstRechargeActivityID {
		return e.firstRechargeClaim(r, ids)
	}
	if e.IsHorseTaskActivity(id) {
		return e.HorseTaskClaim(r, id, ids, false)
	}
	if id == 818 && len(ids) > 0 {
		allFund := true
		for _, cid := range ids {
			if !IsChaosFundCondition(cid) {
				allFund = false
				break
			}
		}
		if allFund {
			return e.ChaosFundClaim(r, id, ids, false)
		}
	}
	if ExpandedActivityTaskKnown(id) && len(ids) > 0 {
		allNew := true
		for _, condition := range ids {
			if !ExpandedActivityTaskID(id, condition) {
				allNew = false
				break
			}
		}
		if allNew {
			return e.ExpandedActivityTaskClaim(nil, r, id, ids)
		}
	}
	if id == 817 {
		return e.JoyLifeSkyAchievementClaim(r, ids)
	}
	if id == 815 {
		return e.SixCampPeakAchievementClaim(r, ids)
	}
	if id == SixCampActivityID {
		return e.SixCampAchievementClaim(r, ids)
	}
	if GenericActivityKnown(id) {
		return e.GenericActivityClaim(r, id, ids, false)
	}
	if freeAdUnlock(id) != 0 {
		return e.FreeAdClaim(r, id, ids)
	}
	if id == InviteActivityID {
		return e.inviteClaim(r, ids)
	}
	current, _, _ := e.greatWeek()
	if Get(r, Key(2004, 8019)) == 0 || id != current || !e.greatOpen() || len(ids) == 0 || len(ids) > len(specialActivities.GreatNation) {
		return nil, Deny("activity claim unavailable")
	}
	day := ((e.Sec()+28800)/86400+3)%7 + 1
	a := NewAward()
	seen := map[int64]bool{}
	rules := map[int64]specialRewardTier{}
	for _, rule := range specialActivities.GreatNation {
		rules[rule.ID] = rule
	}
	for _, condition := range ids {
		tier := condition % 100
		rule, exists := rules[tier]
		if !exists || seen[condition] || condition/100 != day || Get(r, 2323) < rule.Threshold {
			return nil, Deny("activity objective incomplete")
		}
		seen[condition] = true
		key := fmt.Sprintf("great:claim:%d", condition)
		if state(r)[key] == id {
			return nil, Deny("activity reward already claimed")
		}
		if err := e.grantActivitySlots(r, a, activityTaskThemeSlots(id, condition, rule.Rewards), nil, 1); err != nil {
			return nil, err
		}
		state(r)[key] = id
		r.Set(Key(16323, day), Get(r, Key(16323, day))+1)
		r.Set(Key(9323, day), Get(r, Key(9323, day))+1)
	}
	return a, nil
}

// Activity progress is a pure view of the role. Login fires dozens of requests
// that do not touch it; rebuilding the view on each one is the long loading lock.
func (e *Engine) ActivityConditionKey(r *storage.Role) string {
	if r == nil {
		return ""
	}
	start, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	return fmt.Sprintf("%d:%d:%d:%d:%d", r.ID, r.Revision, r.Records, start, day)
}

func (e *Engine) ActivityConditions(r *storage.Role) []any {
	list := e.GenericActivityConditions(r)
	if Get(r, Key(2004, 8008)) > 0 {
		id, _, _ := e.horseActivityWeek()
		if e.rotationAllows(id) {
			if _, data, err := e.HorseTaskConditions(r); err == nil {
				list = append(list, map[string]any{"activityId": id, "conditionDataList": data})
			}
		}
	}
	if e.JoyLifePublished(r) && e.rotationAllows(JoyLifeCivilizationAgainActivityID) {
		if _, data, err := e.JoyLifeSkyAchievementConditions(r); err == nil {
			list = append(list, map[string]any{"activityId": 817, "conditionDataList": data})
		}
	}
	list = e.appendExpandedTaskPush(r, list)
	if Get(r, Key(2004, 8022)) > 0 && e.rotationAllows(818) {
		if _, data, err := e.ChaosFundConditions(r); err == nil {
			for _, raw := range list {
				row := raw.(map[string]any)
				if row["activityId"] == int64(818) {
					row["conditionDataList"] = append(row["conditionDataList"].([]any), data...)
					break
				}
			}
		}
	}
	if Get(r, Key(2004, 1034)) != 0 && e.rotationAllows(SixCampPeakActivityID) {
		if _, data, err := e.SixCampPeakAchievementConditions(r); err == nil {
			list = append(list, map[string]any{"activityId": 815, "conditionDataList": data})
		}
	}
	if Get(r, Key(2004, 1034)) != 0 && e.rotationAllows(SixCampActivityID) {
		if _, data, err := e.SixCampAchievementConditions(r); err == nil {
			list = append(list, map[string]any{"activityId": SixCampActivityID, "conditionDataList": data})
		}
	}
	for _, id := range []int64{FreeAdGiftID, FreeAdWatchID} {
		if Get(r, Key(2004, freeAdUnlock(id))) > 0 && e.rotationAllows(id) {
			_, data := freeAdConditions(r, id)
			list = append(list, map[string]any{"activityId": id, "conditionDataList": data})
		}
	}
	if Get(r, Key(2004, 1005)) != 0 && e.rotationAllows(InviteActivityID) {
		_, invites := inviteConditions(r)
		list = append(list, map[string]any{"activityId": InviteActivityID, "conditionDataList": invites})
	}
	if Get(r, Key(2004, 8019)) == 0 {
		return list
	}
	id, _, _ := e.greatWeek()
	if !e.rotationAllows(id) {
		return list
	}
	_, data := e.greatConditions(r)
	return append(list, map[string]any{"activityId": id, "conditionDataList": data})
}
func (e *Engine) Great(r *storage.Role, op string, id, day int64) (any, error) {
	current, start, end := e.greatWeek()
	if Get(r, Key(2004, 8019)) == 0 || !e.rotationAllows(current) || (op != "resetRank" && id != current) {
		return nil, Deny("great nation activity unavailable")
	}
	switch op {
	case "enter":
		return map[string]any{"round": 1, "group": e.GroupID(), "ageId": max(1, Get(r, 13323)), "serverList": e.ServerList(), "rank": 1, "score": Get(r, 2323), "beginTime": start, "endTime": end, "lastRank": Get(r, 11323), "oldValue": 0, "newValue": Get(r, 2323)}, nil
	case "resetRank":
		if Get(r, 11323) != 0 {
			r.Set(11323, 0)
			r.Set(15323, e.Sec())
		}
		return map[string]any{}, nil
	case "getRank":
		if day < 1 || day > 7 {
			return nil, Deny("invalid activity day")
		}
		currentDay := (e.Sec() + 28800) / 86400
		weekday := (currentDay+3)%7 + 1
		score := Get(r, 2323)
		if day != weekday {
			if day > weekday || state(r)[fmt.Sprintf("great:history-week:%d", day)] != currentDay-(currentDay+3)%7 {
				return map[string]any{"list": []any{}, "myRank": 0, "myValue": 0}, nil
			}
			score = state(r)[fmt.Sprintf("great:history-score:%d", day)]
		}
		// The original UI reads id/score and assumes descending order. Robot
		// type 6 is the client's GreatNation cache type (arg*1000 + type).
		list := []map[string]any{{"id": r.ID, "roleId": r.ID, "playerId": r.ID, "value": score, "score": score}}
		for i := int64(1); i < e.Config.Constants.N("GREAT_NATION_SIZE"); i++ {
			robot := -(1000+i)*1000 - 6
			points := int64(0)
			if i == 1 {
				points = 100
			}
			list = append(list, map[string]any{"id": robot, "roleId": robot, "playerId": robot, "value": points, "score": points})
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i]["score"].(int64) > list[j]["score"].(int64) })
		var rank int64
		for i, row := range list {
			row["rank"] = int64(i + 1)
			if row["id"] == r.ID {
				rank = int64(i + 1)
			}
		}
		return map[string]any{"list": list, "myRank": rank, "myValue": score}, nil
	}
	return nil, Deny("unknown great nation operation")
}
