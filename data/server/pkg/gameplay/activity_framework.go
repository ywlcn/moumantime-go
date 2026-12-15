package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// These definitions are server-owned compatibility rules, not recovered live-ops
// configuration. Instance IDs stay below 900 so client composite keys are exact.
type ActivityPrize struct{ Item, Count int64 }
type ActivitySlots [][]ActivityPrize
type ActivityObjective struct {
	ID, Type, Target, Attribute int64
	// SourceID links additional milestones to an existing authoritative counter.
	SourceID    int64 `json:",omitempty"`
	Normal      ActivitySlots
	Paid        []ActivitySlots
	Client      bool
	RepeatAfter int64
}
type ActivityOffer struct {
	RechargeID                               int64
	NativeMall                               map[string]any
	ID, CostItem, Cost, Limit, Tier, Trigger int64
	Daily, Ad                                bool
	Rewards                                  ActivitySlots
}
type ActivityDefinition struct {
	Round                    int64
	ID, Type, Child, Unlock  int64
	Name                     string
	Publish                  bool
	Conditions               []ActivityObjective
	Mall                     []ActivityOffer
	Rank                     int64
	Formation, Funds, Master bool
	Replacements             []int64
}

func GenericActivityKnown(id int64) bool {
	for _, d := range genericActivityDefinitions() {
		if d.ID == id {
			return true
		}
	}
	return false
}
func (e *Engine) genericDefinition(r *storage.Role, id int64) (ActivityDefinition, error) {
	for _, d := range genericActivityDefinitions() {
		if d.ID == id {
			if Get(r, Key(2004, d.Unlock)) == 0 || d.Type == 105 && Get(r, Key(2004, 1003)) == 0 {
				return d, Deny("activity locked")
			}
			d, err := e.withPaidActivityOffers(d)
			if err != nil {
				return d, err
			}
			d, err = e.withExpandedActivityCatalog(d)
			if err != nil {
				return d, err
			}
			d, err = withActivityShopCompletion(d)
			if err != nil {
				return d, err
			}
			return withBatch17Shops(d)
		}
	}
	return ActivityDefinition{}, Deny("unknown activity instance")
}

type ActivityProgress struct {
	Period             int64
	Joined             bool
	Union, Score       int64
	UnionName          string
	UnionExp, UnionJob int64
	Claim              map[string]bool
	Options            map[string][]int64
	Buys               map[string]int64
	Tiers              map[int64]bool
	Progress           map[int64]int64
	Trigger            map[int64]int64
	TriggerStart       map[int64]int64
	Replacement        int64
	Formation          map[int64]json.RawMessage
	Recharge           int64
	Receipts           map[string]int64
	Repetitions        map[int64]int64
}

func (e *Engine) activityPeriod() (int64, int64, int64) {
	day := (e.Sec() + 28800) / 86400
	start := (day-(day+3)%7)*86400 - 28800
	return start, start + 6*86400, start + 7*86400
}
func (e *Engine) activityProgress(r *storage.Role, id int64) (*ActivityProgress, error) {
	p, err := readPrivate[*ActivityProgress](r, fmt.Sprintf("activity:%d", id))
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if p == nil || (p.Period != start && civilizationFund(id) == nil) {
		p = &ActivityProgress{Period: start}
	}
	if p.Claim == nil {
		p.Claim = map[string]bool{}
	}
	if p.Options == nil {
		p.Options = map[string][]int64{}
	}
	if p.Buys == nil {
		p.Buys = map[string]int64{}
	}
	if p.Tiers == nil {
		p.Tiers = map[int64]bool{}
	}
	if p.Progress == nil {
		p.Progress = map[int64]int64{}
	}
	if id == SeasonQueryActivityID {
		e.prepareSeasonProgress(r, p)
	}
	if id == 808 {
		// DayCount is server-derived, never supplied by clienttrigger or role level.
		day := (e.Sec()-p.Period)/86400 + 1
		for _, condition := range anniversaryFundDefinition().Conditions {
			if condition.Type == 16 {
				p.Progress[condition.ID] = day
			}
		}
	}
	if p.Trigger == nil {
		p.Trigger = map[int64]int64{}
	}
	if p.TriggerStart == nil {
		p.TriggerStart = map[int64]int64{}
	}
	if p.Formation == nil {
		p.Formation = map[int64]json.RawMessage{}
	}
	if p.Repetitions == nil {
		p.Repetitions = map[int64]int64{}
	}
	if id == FreeWeekCardActivityID {
		e.prepareWeekCardTabs(r, p)
	}
	if err := e.prepareSeaTreasureTasks(r, id, p); err != nil {
		return nil, err
	}
	if p.Receipts == nil {
		p.Receipts = map[string]int64{}
	}
	if err := e.prepareAdventureRewardProgress(r, id, p); err != nil {
		return nil, err
	}
	if err := e.prepareJourneyTaskProgress(r, id, p); err != nil {
		return nil, err
	}
	return p, nil
}
func saveActivityProgress(r *storage.Role, id int64, p *ActivityProgress) error {
	return writePrivate(r, fmt.Sprintf("activity:%d", id), p)
}
func (e *Engine) activityOpen() bool     { _, end, _ := e.activityPeriod(); return e.Sec() < end }
func objectiveKey(id, tier int64) string { return fmt.Sprintf("%d:%d", id, tier) }
func (e *Engine) offerKey(o ActivityOffer) string {
	if o.Daily {
		return fmt.Sprintf("%d:%d", o.ID, (e.Sec()+28800)/86400)
	}
	return fmt.Sprint(o.ID)
}
func objectiveValue(r *storage.Role, p *ActivityProgress, c ActivityObjective) int64 {
	if c.Attribute < 0 && civilizationFund(-c.Attribute) != nil {
		return max(p.Progress[c.ID], civilizationFundValue(r, -c.Attribute))
	}
	if c.Type == 389 {
		u, er := readPrivate[*WonderlandUser](r, wonderUserKey)
		if er == nil && u != nil && u.Period == p.Period {
			return u.Explored
		}
		return 0
	}
	if c.SourceID > 0 && !c.Client {
		return p.Progress[c.SourceID]
	}
	if c.Client || c.Type == 1 {
		return p.Progress[c.ID]
	}
	return Get(r, c.Attribute)
}
func (e *Engine) GenericActivityObserve(r *storage.Role) error {
	if err := e.observeShown(r, ZhuoluActivityID, (*Engine).ZhuoluProject); err != nil {
		return err
	}
	if err := e.observeShown(r, RocketActivityID, (*Engine).RocketProject); err != nil {
		return err
	}
	if err := e.observeShown(r, RocketActivityID, (*Engine).RocketMakeProject); err != nil {
		return err
	}
	if err := e.observeShown(r, FeastActivityID, (*Engine).FeastProject); err != nil {
		return err
	}
	if err := e.observeShown(r, 844, (*Engine).LionTreasureProject); err != nil {
		return err
	}
	if err := e.observeShown(r, LuckCardActivityID, (*Engine).LuckCardProject); err != nil {
		return err
	}
	if err := e.observeShown(r, KyotoActivityID, (*Engine).KyotoProject); err != nil {
		return err
	}
	if err := e.observeShown(r, LoveForeverActivityID, (*Engine).LoveForeverProject); err != nil {
		return err
	}
	if err := e.observeShown(r, ChineseChessActivityID, (*Engine).ChineseChessProject); err != nil {
		return err
	}
	if err := e.observeShown(r, SonOfGodsActivityID, (*Engine).SonOfGodsProject); err != nil {
		return err
	}
	if err := e.observeShown(r, TreasureHuntingActivityID, (*Engine).TreasureHuntingProject); err != nil {
		return err
	}
	if err := e.observeShown(r, FairyRabbitActivityID, (*Engine).FairyRabbitProject); err != nil {
		return err
	}
	if err := e.observeShown(r, MusterArmyActivityID, (*Engine).MusterArmyProject); err != nil {
		return err
	}
	if err := e.observeShown(r, TransportActivityID, (*Engine).TransportProject); err != nil {
		return err
	}
	if err := e.observeShown(r, LotteryWheelActivityID, (*Engine).LotteryWheelProject); err != nil {
		return err
	}
	if err := e.observeShown(r, SnakeActivityID, (*Engine).SnakeProject); err != nil {
		return err
	}
	if err := e.observeShown(r, VoyageBuildActivityID, (*Engine).VoyageBuildProject); err != nil {
		return err
	}
	if err := e.observeShown(r, CastSwordActivityID, (*Engine).CastSwordProject); err != nil {
		return err
	}
	if err := e.observeShown(r, JigsawPuzzleActivityID, (*Engine).JigsawPuzzleProject); err != nil {
		return err
	}
	if err := e.observeShown(r, SeaTreasureActivityID, (*Engine).SeaTreasureProject); err != nil {
		return err
	}
	for _, d := range activityCatalog() {
		if Get(r, Key(2004, d.Unlock)) == 0 || !e.rotationAllows(d.ID) {
			continue
		}
		p, err := e.activityProgress(r, d.ID)
		if err != nil {
			return err
		}
		if e.activityOpen() || d.Type == 105 {
			if !p.Joined {
				p.Joined = true
				p.Union = Get(r, 1052)
				p.UnionName, _ = r.Attributes["2052"].(string)
				p.UnionExp = Get(r, 4052)
				p.UnionJob = Get(r, 1051)
			}
			if d.ID != RocketActivityID && d.ID != ZhuoluActivityID && d.ID != FeastActivityID && d.ID != SongRankActivityID && d.ID != CastSwordActivityID && d.ID != LuckCardActivityID && d.ID != LoveForeverActivityID && d.ID != WithYouActivityID && d.ID != ChineseChessActivityID && d.ID != SnakeActivityID && d.ID != MusterArmyActivityID && d.ID != SonOfGodsActivityID && d.ID != SeasonQueryActivityID {
				p.Score = Get(r, 5001)
			}
			for _, c := range d.Conditions {
				if !c.Client {
					p.Progress[c.ID] = objectiveValue(r, p, c)
				}
			}
		}
		if err = saveActivityProgress(r, d.ID, p); err != nil {
			return err
		}
		e.projectGenericActivity(r, d, p)
	}
	return nil
}
func (e *Engine) genericMain(d ActivityDefinition) any {
	start, end, show := e.activityPeriod()
	if d.Type == 105 {
		start, end, show = 1609459200, 4102444800, 4102444800
	}
	return map[string]any{"activityId": d.ID, "type": int(d.Type), "childType": d.Child, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": end * 1000, "endShowTime": show * 1000, "settleEndTime": end * 1000, "name": d.Name, "sort": 10, "round": max(int64(1), d.Round)}
}
func (e *Engine) GenericActivityMain(r *storage.Role) []any {
	out := []any{}
	for _, d := range activityCatalog() {
		if d.Publish && Get(r, Key(2004, d.Unlock)) > 0 && (d.Type != 105 || Get(r, Key(2004, 1003)) > 0) {
			out = append(out, e.genericMain(d))
		}
	}
	return out
}
func prizeString(s ActivitySlots) string {
	groups := []string{}
	for _, slot := range s {
		a := []string{}
		for _, p := range slot {
			a = append(a, fmt.Sprintf("%d=%d", p.Item, p.Count))
		}
		groups = append(groups, strings.Join(a, "|"))
	}
	if len(groups) == 1 {
		return groups[0] + ";"
	}
	return strings.Join(groups, ";")
}

// Plain condition rewards use a flat list. A semicolon makes the original
// client treat even a single fixed reward as an optional reward slot.
func conditionPrizeString(s ActivitySlots) string {
	fixed := []string{}
	for _, slot := range s {
		if len(slot) != 1 || slot[0].Count <= 0 {
			return prizeString(s)
		}
		fixed = append(fixed, fmt.Sprintf("%d=%d", slot[0].Item, slot[0].Count))
	}
	return strings.Join(fixed, "|")
}
func (e *Engine) genericConditions(r *storage.Role, d ActivityDefinition, p *ActivityProgress) ([]any, []any) {
	config := []any{}
	title, desc := civilizationFundTitle(d)
	for _, c := range d.Conditions {
		paid := []string{}
		for _, tier := range c.Paid {
			slots := []string{}
			for _, slot := range tier {
				a := []string{}
				for _, v := range slot {
					a = append(a, fmt.Sprintf("%d=%d", v.Item, v.Count))
				}
				slots = append(slots, strings.Join(a, "$"))
			}
			paid = append(paid, strings.Join(slots, "|"))
		}
		ext := ""
		if d.Type == 108 {
			ext = "4"
		}
		if d.ID == CastSwordActivityID {
			ext = "1"
			if c.ID == 2 {
				ext = "2"
			}
		}
		refresh := 0
		if c.RepeatAfter > 0 {
			refresh = 3
		}
		if d.Master && len(c.Paid) > 0 {
			paid = []string{}
			for _, slot := range c.Paid[0] {
				for _, v := range slot {
					paid = append(paid, fmt.Sprintf("%d=%d", v.Item, v.Count))
				}
			}
			paid = []string{strings.Join(paid, "|")}
		}
		config = append(config, map[string]any{"activityId": d.ID, "conditionId": c.ID, "type": c.Type, "title": title, "desc": desc, "param": []string{strconv.FormatInt(c.Target, 10)}, "rewards": conditionPrizeString(c.Normal), "masterRewards": strings.Join(paid, ";"), "extendParam": ext, "extendParam2": "", "jumpId": 0, "group": 1, "refresh": refresh, "limitOptionalGroup": 0, "serverRound": 1})
	}
	return config, e.genericConditionData(r, d, p)
}

// genericConditionData is the progress half of genericConditions. The login push
// discards the static config, so it must not format those reward strings.
func (e *Engine) genericConditionData(r *storage.Role, d ActivityDefinition, p *ActivityProgress) []any {
	WeekCardPrepare(d, p)
	data := []any{}
	for _, c := range d.Conditions {
		multi := []any{}
		opts := map[string]any{}
		for i := range c.Paid {
			tier := int64(i + 1)
			multi = append(multi, map[string]any{"index": i, "getReward": p.Claim[objectiveKey(c.ID, tier)]})
			v := p.Options[objectiveKey(c.ID, tier)]
			if len(v) == 0 {
				v = make([]int64, len(c.Paid[i]))
				for j, slot := range c.Paid[i] {
					if len(slot) > 1 {
						v[j] = -1
					}
				}
			}
			opts[fmt.Sprint(tier)] = v
		}
		value := p.Progress[c.ID]
		if e.activityOpen() || d.Type == 105 {
			value = objectiveValue(r, p, c)
		}
		normalOpts := map[string]int64{}
		for i := range c.Normal {
			v := int64(0)
			if opts := p.Options[objectiveKey(c.ID, 0)]; i < len(opts) {
				v = opts[i] + 1
			}
			normalOpts[fmt.Sprint((d.ID*100000+c.ID)*10+int64(i))] = v
		}
		data = append(data, map[string]any{"conditionId": c.ID, "value": fmt.Sprint(value), "getReward": p.Claim[objectiveKey(c.ID, 0)], "getMasterRewards": d.Master && p.Claim[objectiveKey(c.ID, 1)], "multiReward": multi, "infinites": p.Repetitions[c.ID], "battleFundOptional": opts, "conditionNormalRewardSlotOpt": normalOpts})
	}
	return data
}
func (e *Engine) GenericActivityDetail(r *storage.Role, id int64) (any, error) {
	if id == 817 {
		return e.JoyLifeSkyDetail(r)
	}
	if id == JoyLifeCivilizationActivityID {
		return e.JoyLifeCivilDetail(r)
	}
	if id == SkyBattleActivityID {
		return e.SkyBattleDetail(r)
	}
	d, err := e.genericDefinition(r, id)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	config, data := e.genericConditions(r, d, p)
	mall, counts := []any{}, []any{}
	for _, o := range d.Mall {
		category := int64(0)
		price := "0"
		if o.Cost > 0 {
			price = fmt.Sprintf("%d=%d", o.CostItem, o.Cost)
		}
		if o.Ad {
			category = -1
		}
		refresh := 0
		if o.Daily {
			refresh = 1
		}
		fund := ""
		if o.Tier > 0 {
			fund = fmt.Sprintf("%d|7|0|1", o.Tier)
		}
		mall = append(mall, map[string]any{"activityId": id, "fundParam": fund, "buyUnlock": 0, "buyUnlockType": 0, "serverRound": 1, "mallTempMsg": map[string]any{"id": o.ID, "name": "活动礼包", "shopType": 227, "reward": prizeString(o.Rewards), "category": category, "price": price, "rechargeId": "0", "oldPrice": "0", "priceAdd": 0, "isDouble": 0, "buyLimitType": refresh, "buyLimit": o.Limit, "sort": o.ID, "param": "0|0|0|0", "onePurchaseLimit": o.Limit}})
		counts = append(counts, map[string]any{"mallId": o.ID, "count": p.Buys[e.offerKey(o)]})
		if o.RechargeID > 0 {
			x := mall[len(mall)-1].(map[string]any)
			x["serverRound"] = d.Round
			native := map[string]any{}
			for key, value := range o.NativeMall {
				native[key] = value
			}
			native["reward"] = prizeString(o.Rewards)
			// LocalActivityMall stores an encoded text-pool ID, not display text.
			native["name"] = fmt.Sprintf("活动自选礼包（%d通宝）", o.Cost)
			native["onePurchaseLimit"] = int64(1)
			x["mallTempMsg"] = native
		}
	}
	triggers := []any{}
	for _, o := range d.Mall {
		if end := p.Trigger[o.Trigger]; o.Trigger > 0 && end > 0 {
			triggers = append(triggers, map[string]any{"conditionId": o.Trigger, "endTime": end * 1000, "triggerMallId": []int64{o.ID}})
		}
	}
	params := []any{}
	if id == SnakeActivityID {
		params = snakeParams()
	}
	if id == CastSwordActivityID {
		params = castSwordParams()
	}
	if id == SongRankActivityID {
		params = SongRankParams()
	}
	if len(d.Replacements) > 0 {
		parts := []string{}
		for _, id := range d.Replacements {
			parts = append(parts, fmt.Sprintf("%d=%d", d.Replacements[0], id))
		}
		params = append(params, map[string]any{"param": "COMMON_REPLACE_REWARD", "value": strings.Join(parts, "|")}, map[string]any{"param": "COMMON_REPLACE_REWARD_CAN_CHANGE", "value": "1"})
	}
	if d.ID == 808 {
		params = append(params, map[string]any{"param": "FUND_MASTER_PARAM", "value": "100|1"}, map[string]any{"param": "FUND_BEST_PARAM", "value": "200|1"})
		for _, v := range [][2]string{{"value1", "100"}, {"value2", "200"}, {"rate1", "1"}, {"rate2", "1"}, {"unlockAward1", "0"}, {"unlockAward2", "0"}, {"fundNormal", "普通奖励"}, {"fundMaster", "高级奖励"}, {"fundBest", "豪华奖励"}} {
			params = append(params, map[string]any{"param": v[0], "value": v[1]})
		}
	}
	selections := []any{}
	for _, o := range d.Mall {
		items := []any{}
		for i, v := range p.Options["mall:"+fmt.Sprint(o.ID)] {
			if v >= 0 {
				if o.RechargeID > 0 {
					if i >= len(o.Rewards) || len(o.Rewards[i]) < 2 {
						continue
					}
					items = append(items, map[string]any{"index": i - 1, "selectIndex": v})
					continue
				}
				items = append(items, map[string]any{"index": i, "selectIndex": v})
			}
		}
		selections = append(selections, map[string]any{"mallId": o.ID, "selectItem": items})
	}
	player, _ := json.Marshal(map[string]any{"triggerGiftDataMsg": triggers, "mallSelectItemsMsg": selections, "replaceIndex": p.Replacement})
	ranks := genericRankConfig(id, d.Rank)
	detail := map[string]any{"activityId": id, "detailConfig": map[string]any{"md5": fmt.Sprintf("activity-v123-%d-%d", id, p.Period), "commonConfig": map[string]any{"mainConfig": e.genericMain(d), "conditionConfig": config, "mallConfig": mall, "paramConfig": params, "lotteryConfig": []any{}, "rankConfig": ranks}, "uniqueConfig": "{}"}, "conditionDataList": data, "mallBuyCountList": counts, "playerData": string(player)}
	if id == 808 {
		decorateAnniversaryFund(detail)
	}
	if id == 801 {
		detail["detailConfig"].(map[string]any)["md5"] = fmt.Sprintf("growth-fund-v2-%d", p.Period)
	}
	if err := e.DecorateWeekCardActivity(d, p, detail); err != nil {
		return nil, err
	}
	if err := decorateSeaTreasureDetail(d, detail); err != nil {
		return nil, err
	}
	e.decorateSeasonQuery(r, d, detail)
	if d.ID == RocketActivityID {
		e.decorateRocket(detail)
	}
	decorateJigsawPuzzleDetail(d, detail)
	decorateVoyageBuild(d, detail)
	decorateLotteryWheel(d, detail)
	decorateLionTreasure(d, detail)
	e.decorateTransport(d, detail)
	DecorateLaurelDetail(d, detail)
	e.ApplyFiveHillLocalDetail(d, detail)
	e.ApplyEvergrandeLocalDetail(d, detail)
	e.ApplyBudoLocalDetail(d, detail)
	e.ApplyFourSeaLocalDetail(r, d, detail)
	decorateMusterArmy(d, detail)
	e.decorateSonOfGods(d, detail)
	if err := e.decorateTreasureHunting(r, d, detail); err != nil {
		return nil, err
	}
	if err := e.decorateKyoto(r, d, detail); err != nil {
		return nil, err
	}
	if err := e.decorateFairyRabbit(r, d, detail); err != nil {
		return nil, err
	}
	if id == CastSwordActivityID {
		raw, _ := json.Marshal(castSwordUnique())
		detail["detailConfig"].(map[string]any)["uniqueConfig"] = string(raw)
		for _, row := range config {
			x := row.(map[string]any)
			if x["conditionId"] == int64(1) {
				x["param"] = []string{"1", "2"}
			}
		}
		for _, row := range mall {
			x := row.(map[string]any)["mallTempMsg"].(map[string]any)
			x["shopType"] = 345
			if x["id"].(int64) >= 5 {
				x["shopType"] = 346
			}
		}
	}
	if id == SnakeActivityID {
		raw, _ := json.Marshal(e.snakeUnique())
		detail["detailConfig"].(map[string]any)["uniqueConfig"] = string(raw)
	}
	if id == WithYouActivityID {
		decorateWithYou(detail)
	}
	if id == ChineseChessActivityID {
		decorateChineseChess(detail)
	}
	if id == LoveForeverActivityID {
		decorateLoveForever(detail)
	}
	if id == LuckCardActivityID {
		decorateLuckCard(detail)
	}
	if id == FeastActivityID {
		decorateFeast(detail)
	}
	if id == ZhuoluActivityID {
		decorateZhuolu(detail)
	}
	decorateExpandedActivityCatalog(d, detail)
	decorateActivityMilestones(d, detail)
	e.decoratePromotionalActivity(d, detail)
	decorateSeaTreasureTasks(d, detail)
	decorateAdventureRewards(d, detail)
	decorateJourneyTasks(d, detail)
	decorateActivityShopCompletion(d, detail)
	if d.ID == 847 || d.ID == 868 || d.ID == 864 {
		if _, err := e.DecorateExpandedActivityTasks(nil, r, d.ID, detail); err != nil {
			return nil, err
		}
	}
	decorateBatch17Shops(d, detail)
	if err := stampActivityConfig(detail); err != nil {
		return nil, err
	}
	return detail, nil
}
func (e *Engine) GenericActivityConditions(r *storage.Role) []any {
	list := []any{}
	for _, d := range activityCatalog() {
		if Get(r, Key(2004, d.Unlock)) == 0 || !e.rotationAllows(d.ID) {
			continue
		}
		p, err := e.activityProgress(r, d.ID)
		if err != nil {
			continue
		}
		data := e.genericConditionData(r, d, p)
		list = append(list, map[string]any{"activityId": d.ID, "conditionDataList": data})
	}
	return list
}
