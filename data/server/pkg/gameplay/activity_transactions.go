package gameplay

import (
	"encoding/json"
	"fmt"
	"math"
	"shiguang/pkg/storage"
)

func activityNumber(v any) (int64, bool) {
	switch n := v.(type) {
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		if n <= 9007199254740991 {
			return int64(n), true
		}
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) == n && math.Abs(n) <= 9007199254740991 {
			return int64(n), true
		}
	}
	return 0, false
}
func activityList(v any) ([]int64, error) {
	a, ok := v.([]any)
	if !ok || len(a) == 0 || len(a) > 100 {
		return nil, Deny("invalid activity list")
	}
	out := []int64{}
	for _, v := range a {
		n, ok := activityNumber(v)
		if !ok {
			return nil, Deny("invalid activity number")
		}
		out = append(out, n)
	}
	return out, nil
}
func objective(d ActivityDefinition, id int64) (ActivityObjective, error) {
	for _, c := range d.Conditions {
		if c.ID == id {
			return c, nil
		}
	}
	return ActivityObjective{}, Deny("unknown activity condition")
}
func offer(d ActivityDefinition, id int64) (ActivityOffer, error) {
	for _, o := range d.Mall {
		if o.ID == id {
			return o, nil
		}
	}
	return ActivityOffer{}, Deny("unknown activity mall")
}
func validOptions(slots ActivitySlots, opts []int64) error {
	if len(slots) == 0 || len(slots) != len(opts) {
		return Deny("invalid option slot count")
	}
	for i, n := range opts {
		if n < 0 || n >= int64(len(slots[i])) {
			return Deny("invalid reward option")
		}
	}
	return nil
}
func (e *Engine) grantActivitySlots(r *storage.Role, a *Award, slots ActivitySlots, opts []int64, count int64) error {
	if len(slots) == 0 {
		return nil
	}
	if len(opts) == 0 {
		opts = make([]int64, len(slots))
		for _, s := range slots {
			if len(s) != 1 {
				return Deny("select reward options first")
			}
		}
	}
	if err := validOptions(slots, opts); err != nil {
		return err
	}
	for i, n := range opts {
		v := slots[i][n]
		if v.Count <= 0 || count <= 0 || v.Count > math.MaxInt64/count {
			return Deny("invalid reward amount")
		}
		if err := e.Grant(r, a, v.Item, v.Count*count); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) selectActivityCondition(p *ActivityProgress, d ActivityDefinition, args map[string]any, fund bool) error {
	id, ok := activityNumber(args["conditionId"])
	if !ok {
		return Deny("invalid condition ID")
	}
	c, err := objective(d, id)
	if err != nil {
		return err
	}
	tier := int64(0)
	field := "optionList"
	slots := c.Normal
	if fund {
		tier, ok = activityNumber(args["level"])
		if !ok || tier < 1 || tier > int64(len(c.Paid)) {
			return Deny("invalid fund tier")
		}
		slots = c.Paid[tier-1]
		field = "grids"
	}
	opts, err := activityList(args[field])
	if err != nil {
		return err
	}
	if err = validOptions(slots, opts); err != nil {
		return err
	}
	k := objectiveKey(id, tier)
	if p.Claim[k] {
		return Deny("reward already claimed")
	}
	p.Options[k] = opts
	return nil
}
func (e *Engine) selectActivityMall(p *ActivityProgress, d ActivityDefinition, args map[string]any) error {
	id, ok := activityNumber(args["mallId"])
	if !ok {
		return Deny("invalid mall ID")
	}
	o, err := offer(d, id)
	if err != nil {
		return err
	}
	list, ok := args["selectItem"].([]any)
	if !ok || len(list) == 0 || len(list) > len(o.Rewards) {
		return Deny("invalid mall selection")
	}
	key := "mall:" + fmt.Sprint(id)
	opts := append([]int64(nil), p.Options[key]...)
	if len(opts) != len(o.Rewards) {
		opts = make([]int64, len(o.Rewards))
		for i, s := range o.Rewards {
			if len(s) > 1 {
				opts[i] = -1
			}
		}
	}
	seen := map[int64]bool{}
	for _, raw := range list {
		x, ok := raw.(map[string]any)
		if !ok {
			return Deny("invalid selection")
		}
		index, ok := activityNumber(x["index"])
		v, valid := activityNumber(x["selectIndex"])
		// Native cash mall sends slotIndex-1 and restores it with index+1.
		if o.RechargeID > 0 && ok {
			index++
			if index < 0 || index >= int64(len(o.Rewards)) || len(o.Rewards[index]) < 2 {
				return Deny("invalid paid reward slot")
			}
		}
		if !ok || !valid || index < 0 || index >= int64(len(opts)) || seen[index] || v < 0 || v >= int64(len(o.Rewards[index])) {
			return Deny("invalid selection index")
		}
		seen[index] = true
		opts[index] = v
	}
	p.Options[key] = opts
	return nil
}
func (e *Engine) claimGenericActivity(r *storage.Role, d ActivityDefinition, p *ActivityProgress, ids []int64, fund bool) (*Award, error) {
	if err := e.validateSeasonClaims(d, p, ids); err != nil {
		return nil, err
	}
	if err := e.civilizationFundPredecessors(r, d.ID); err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, Deny("invalid condition list")
	}
	a := NewAward()
	seen := map[int64]bool{}
	claimed := false
	for _, id := range ids {
		if seen[id] {
			return nil, Deny("duplicate condition")
		}
		seen[id] = true
		c, err := objective(d, id)
		if err != nil {
			return nil, err
		}
		v := p.Progress[id]
		if e.activityOpen() || d.Type == 105 {
			v = objectiveValue(r, p, c)
		}
		if v < c.Target {
			return nil, Deny("activity objective incomplete")
		}
		if c.RepeatAfter > 0 {
			available := max(int64(0), (v-c.RepeatAfter)/c.Target) - p.Repetitions[id]
			if available <= 0 {
				return nil, Deny("repeat objective incomplete")
			}
			if err = e.grantActivitySlots(r, a, c.Normal, p.Options[objectiveKey(id, 0)], available); err != nil {
				return nil, err
			}
			p.Repetitions[id] += available
			claimed = true
			continue
		}
		for tier := int64(0); tier <= int64(len(c.Paid)); tier++ {
			if tier > 0 && (!fund || !p.Tiers[tier]) {
				continue
			}
			key := objectiveKey(id, tier)
			if p.Claim[key] {
				continue
			}
			slots := c.Normal
			if tier > 0 {
				slots = c.Paid[tier-1]
			}
			if len(slots) == 0 {
				continue
			}
			if err = e.grantActivitySlots(r, a, slots, p.Options[key], 1); err != nil {
				return nil, err
			}
			p.Claim[key] = true
			claimed = true
		}
	}
	if !claimed {
		return nil, Deny("no unclaimed eligible activity reward")
	}
	return a, nil
}
func (e *Engine) GenericActivityClaim(r *storage.Role, id int64, ids []int64, fund bool) (*Award, error) {
	if id == 810 {
		return e.claimWeekCardTabs(r, ids, -1)
	}
	d, err := e.genericDefinition(r, id)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	a, err := e.claimGenericActivity(r, d, p, ids, fund)
	if err != nil {
		return nil, err
	}
	if err = saveActivityProgress(r, id, p); err != nil {
		return nil, err
	}
	return a, nil
}

// All calls run inside Context.Mutate. A later failure rolls back options,
// debits, prizes, receipts and claim flags together.
func (e *Engine) GenericActivityCommand(r *storage.Role, id int64, op string, args map[string]any) (any, error) {
	if id == 818 {
		mid, _ := activityNumber(args["mallId"])
		if op == "buyMall" && IsChaosFundOffer(mid) || op == "getBattlePassRewards" || op == "getFundsAward" {
			return e.ChaosFundCommand(r, id, op, args)
		}
	}
	if op == "buyMall" && id == RocketActivityID {
		if mid, ok := activityNumber(args["mallId"]); ok && IsRocketCompletionShopOffer(mid) {
			return nil, Deny("rocket pioneer purchase requires world transaction")
		}
	}
	if op == "buyMall" && (id == 809 || id == 813 || id == 814 || id == 816 || id == 817 || id == 818) {
		if mid, ok := activityNumber(args["mallId"]); ok && completionShopHasOffer(id, mid) {
			return e.CompletionShopBuy(r, id, args)
		}
	}
	if e.IsHorseTaskActivity(id) {
		return e.HorseTaskCommand(r, id, op, args)
	}
	if id == FreeWeekCardActivityID && op == "getFundsAward" {
		kind, ok := activityNumber(args["type"])
		if !ok || kind != 0 && kind != 3 {
			return nil, Deny("invalid weekly reward type")
		}
		return e.claimWeekCardTabs(r, nil, kind)
	}
	if id == 817 && op == "buyMall" {
		return e.JoyLifeSkyShopBuy(r, args)
	}
	if id == JoyLifeCivilizationActivityID && op == "buyMall" {
		return e.JoyLifeCivilShopBuy(r, args)
	}
	if id == SkyBattleActivityID && op == "buyMall" {
		return e.SkyBattleShopBuy(r, args)
	}
	if err := WeekCardCommandAllowed(id, op); err != nil {
		return nil, err
	}
	d, err := e.genericDefinition(r, id)
	if err != nil {
		return nil, err
	}
	if err = e.civilizationFundPredecessors(r, id); err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	feastShop := false
	if id == FeastActivityID && op == "buyMall" {
		mid, valid := activityNumber(args["mallId"])
		_, _, showEnd := e.activityPeriod()
		feastShop = valid && mid >= 5 && mid <= 7 && e.Sec() < showEnd
	}
	if !e.activityOpen() && d.Type != 105 && !feastShop && op != "getBattlePassRewards" && op != "getFundsAward" {
		return nil, Deny("activity is settling")
	}
	var result any = map[string]any{}
	switch op {
	case "setConditionOptionRewards", "battleFundConditionOptionReward":
		err = e.selectActivityCondition(p, d, args, op == "battleFundConditionOptionReward")
	case "batchSetConditionOptionRewards", "batchBattleFundConditionOptionReward":
		field := "conditionOptionRewardList"
		fund := op == "batchBattleFundConditionOptionReward"
		if fund {
			field = "list"
		}
		list, ok := args[field].([]any)
		if !ok || len(list) == 0 || len(list) > 100 {
			return nil, Deny("invalid option batch")
		}
		seen := map[string]bool{}
		for _, raw := range list {
			x, ok := raw.(map[string]any)
			if !ok {
				return nil, Deny("invalid option batch entry")
			}
			key := fmt.Sprint(x["conditionId"], ":", x["level"])
			if seen[key] {
				return nil, Deny("duplicate condition selection")
			}
			seen[key] = true
			if err = e.selectActivityCondition(p, d, x, fund); err != nil {
				return nil, err
			}
		}
	case "optionalGiftSelect", "optionalGiftBatchSelect":
		var list []any
		if op == "optionalGiftSelect" {
			list = []any{args["mallSelectItemsMsg"]}
		} else {
			list, _ = args["mallSelectItemsMsgList"].([]any)
		}
		if len(list) == 0 || len(list) > 100 {
			return nil, Deny("invalid mall option batch")
		}
		seen := map[int64]bool{}
		for _, raw := range list {
			x, ok := raw.(map[string]any)
			if !ok {
				return nil, Deny("invalid mall option entry")
			}
			mid, _ := activityNumber(x["mallId"])
			if seen[mid] {
				return nil, Deny("duplicate mall selection")
			}
			seen[mid] = true
			if err = e.selectActivityMall(p, d, x); err != nil {
				return nil, err
			}
		}
	case "buyMall", "adBuy", "tongBaoBuy":
		mid, ok := activityNumber(args["mallId"])
		if !ok {
			return nil, Deny("invalid mall ID")
		}
		o, er := offer(d, mid)
		if er != nil {
			return nil, er
		}
		if (o.RechargeID > 0) != (op == "tongBaoBuy") {
			return nil, Deny("activity payment route mismatch")
		}
		field := "count"
		if op == "adBuy" {
			field = "buyCount"
		}
		count, ok := activityNumber(args[field])
		if op == "tongBaoBuy" && count != 1 {
			return nil, Deny("one paid product per request")
		}
		if !ok || count <= 0 || count > 100 || op == "adBuy" && !o.Ad {
			return nil, Deny("invalid activity purchase")
		}
		key := e.offerKey(o)
		if p.Buys[key]+count > o.Limit {
			return nil, Deny("activity purchase limit")
		}
		if o.Trigger > 0 && p.Trigger[o.Trigger] <= e.Sec() {
			return nil, Deny("trigger gift expired")
		}
		if id == 808 {
			if (mid == 1 || mid == 3 || mid == 4) && p.Tiers[1] {
				return nil, Deny("anniversary entitlement already owned")
			}
			if mid == 3 && Get(r, Key(13005, 122383)) < 1 {
				return nil, Deny("anniversary coupon required")
			}
		}
		if o.Cost > 0 {
			if o.Cost > math.MaxInt64/count {
				return nil, Deny("cost overflow")
			}
			if err = Spend(r, o.CostItem, o.Cost*count); err != nil {
				return nil, err
			}
		}
		a := NewAward()
		rewards := o.Rewards
		if len(d.Replacements) > 0 {
			if p.Replacement < 1 || p.Replacement > int64(len(d.Replacements)) {
				return nil, Deny("select activity theme first")
			}
			rewards = make(ActivitySlots, len(o.Rewards))
			for i, slot := range o.Rewards {
				rewards[i] = append([]ActivityPrize(nil), slot...)
				for j := range rewards[i] {
					if rewards[i][j].Item == d.Replacements[0] {
						rewards[i][j].Item = d.Replacements[p.Replacement-1]
					}
				}
			}
		}
		if err = e.grantActivitySlots(r, a, rewards, p.Options["mall:"+fmt.Sprint(mid)], count); err != nil {
			return nil, err
		}
		p.Buys[key] += count
		if id == 808 && (mid == 1 || mid == 3) {
			if mid == 3 {
				if err = Spend(r, 122383, 1); err != nil {
					return nil, err
				}
			}
			p.Buys["1"], p.Buys["3"] = 1, 1
		}
		if o.Tier > 0 {
			p.Tiers[o.Tier] = true
		}
		result = a
	case "getBattlePassRewards":
		ids, er := activityList(args["idList"])
		if er != nil {
			return nil, er
		}
		result, err = e.claimGenericActivity(r, d, p, ids, true)
	case "getFundsAward":
		if !d.Funds {
			return nil, Deny("not a funds activity")
		}
		ids := []int64{}
		for _, c := range d.Conditions {
			if id == SeasonQueryActivityID && c.Type != 557 {
				continue
			}
			value := p.Progress[c.ID]
			if e.activityOpen() || d.Type == 105 {
				value = objectiveValue(r, p, c)
			}
			eligible := !p.Claim[objectiveKey(c.ID, 0)]
			for i := range c.Paid {
				tier := int64(i + 1)
				eligible = eligible || p.Tiers[tier] && !p.Claim[objectiveKey(c.ID, tier)]
			}
			if value >= c.Target && eligible {
				ids = append(ids, c.ID)
			}
		}
		result, err = e.claimGenericActivity(r, d, p, ids, true)
	case "clienttrigger":
		progress, ok := activityNumber(args["progress"])
		if !ok || progress != 1 {
			return nil, Deny("invalid client activity progress")
		}
		found := false
		for _, c := range d.Conditions {
			if c.Client && c.Type == 888 {
				p.Progress[c.ID] = max(p.Progress[c.ID], progress)
				found = true
			}
		}
		if !found {
			return nil, Deny("activity has no client objective")
		}
	case "triggerGift":
		cid, ok := activityNumber(args["extendParam"])
		reason, valid := activityNumber(args["triggerReason"])
		if !ok || !valid || reason < 1 || reason > 11 || d.Type != 108 {
			return nil, Deny("invalid gift trigger")
		}
		c, er := objective(d, cid)
		if er != nil {
			return nil, er
		}
		if objectiveValue(r, p, c) < c.Target {
			return nil, Deny("gift trigger condition incomplete")
		}
		if p.Trigger[cid] > 0 {
			return nil, Deny("gift already triggered this period")
		}
		_, end, _ := e.activityPeriod()
		p.Trigger[cid] = min(e.Sec()+3600, end)
		p.TriggerStart[cid] = e.Sec()
	case "setReplaceIndex":
		index, ok := activityNumber(args["index"])
		if !ok || index < 1 || index > int64(len(d.Replacements)) {
			return nil, Deny("invalid replacement index")
		}
		if p.Replacement != 0 && p.Replacement != index {
			return nil, Deny("activity choice is final")
		}
		p.Replacement = index
	case "syncFormation":
		index, ok := activityNumber(args["index"])
		if !ok || index < 1 || index > 3 || !d.Formation {
			return nil, Deny("invalid activity formation")
		}
		_, end, _ := e.activityPeriod()
		if e.Sec() >= end-3600 {
			return nil, Deny("activity formation locked")
		}
		team, teamErr := e.FormationBattleTeam(r, index)
		if teamErr != nil {
			return nil, teamErr
		}
		p.Formation[index], err = json.Marshal(team)
		result = map[string]any{"index": index}
	default:
		return nil, Deny("unknown shared activity operation")
	}
	if err != nil {
		return nil, err
	}
	if err = saveActivityProgress(r, id, p); err != nil {
		return nil, err
	}
	e.projectGenericActivity(r, d, p)
	return result, nil
}

func (e *Engine) projectGenericActivity(r *storage.Role, d ActivityDefinition, p *ActivityProgress) {
	for _, c := range d.Conditions {
		typeKey := d.ID*10000 + c.Type*10
		// Voyage exposes the fund as original client condition 131 while its
		// server objective is the authoritative build count.
		if d.ID == VoyageBuildActivityID && c.ID == 2 {
			typeKey = d.ID*10000 + 131*10
		}
		if d.ID == MusterArmyActivityID && c.ID == 1 {
			typeKey = d.ID*10000 + 122*10
		}
		if d.Master {
			r.Set(Key(17063, typeKey), p.Tiers[1])
		}
		for i := range c.Paid {
			r.Set(Key(21063, typeKey*10+int64(i)), p.Tiers[int64(i+1)])
		}
	}
	for order, o := range d.Mall {
		for i := range o.Rewards {
			v := int64(0)
			if opts := p.Options["mall:"+fmt.Sprint(o.ID)]; i < len(opts) {
				v = opts[i] + 1
			}
			r.Set(Key(23063, (d.ID*1000+int64(order+1))*10+int64(i+1)), v)
		}
	}
	r.Set(Key(30063, d.ID), p.Replacement)
	projectJourneyTaskEntitlements(r, d, p)
	ProjectWeekCardActivity(r, d)
	if d.Type == 108 {
		r.Set(Key(3063, 4), p.TriggerStart[1]*1000)
		r.Set(Key(53063, 4), p.Trigger[1]*1000)
	}
	if d.Rank > 0 {
		r.Set(Key(2017, d.ID*10000+d.Rank), p.Claim["rank"])
		r.Set(Key(5017, d.ID*10000+d.Rank), p.Claim["vote"])
	}
}
