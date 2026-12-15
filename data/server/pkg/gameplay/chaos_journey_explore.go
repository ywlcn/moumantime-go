package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const ChaosJourneyActivityID int64 = 818
const chaosJourneyStateKey = "chaos-journey:explore:v1"

// One owned energy discovers a durable pending event. Caves and PVE retain
// their existing rules; the shared-world wrapper may select a real PVP target.
type ChaosJourneyExploreState struct {
	Buffs                                                          map[int64]int64
	LastPVPAttack                                                  int64
	Battles                                                        []ChaosJourneyPVPBattle
	HP, MaxHP, Life, Kills, Streak, Deaths, HitSeq, ProtectedUntil int64
	PVPAccount                                                     string
	PVPLife                                                        int64
	Period, Region, Serial, Score                                  int64
	LastDiscover                                                   int64
	Entered                                                        bool
	Event                                                          *ChaosJourneyExploreEvent
	Logs                                                           []ChaosJourneyExploreLog
}
type ChaosJourneyExploreEvent struct {
	TargetPlayerID      int64   `json:"targetPlayerId,omitempty" msgpack:"targetPlayerId,omitempty"`
	GiantSkinList       []int64 `json:"giantSkinList,omitempty" msgpack:"giantSkinList,omitempty"`
	ID                  int64   `json:"eventId" msgpack:"eventId"`
	Discovered          int64   `json:"discoverTime" msgpack:"discoverTime"`
	CurHP               string  `json:"curHp,omitempty" msgpack:"curHp,omitempty"`
	MaxHP               string  `json:"maxHp,omitempty" msgpack:"maxHp,omitempty"`
	AttackCount         int64   `json:"attackCount" msgpack:"attackCount"`
	MaxExtraAttackCount int64   `json:"maxExtraAttackCount" msgpack:"maxExtraAttackCount"`
	NextAttackTime      int64   `json:"nextAttackTime" msgpack:"nextAttackTime"`
}

func (e *Engine) ChaosJourneyExplore(actor *storage.Role, op string, activity, count, wonder, energy int64) (any, error) {
	if activity != ChaosJourneyActivityID || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos journey locked")
	}
	if op != "enter" && op != "leave" && op != "explore" && op != "executeEvent" {
		return nil, Deny("unknown chaos journey operation")
	}
	period, end, _ := e.activityPeriod()
	if (op == "explore" || op == "executeEvent") && (e.Sec() < period+86400 || e.Sec() >= end) {
		return nil, Deny("chaos exploration activity ended")
	}
	state, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	if state == nil || state.Period != period {
		state = &ChaosJourneyExploreState{Period: period, Region: 1}
	}
	if err = e.chaosPVPHealth(actor, state); err != nil {
		return nil, err
	}
	award := NewAward()
	var fight map[string]any
	switch op {
	case "enter":
		state.Entered = true
	case "leave":
		state.Entered = false
		state.HitSeq++
	case "explore":
		if state.MaxHP > 0 && state.HP <= 0 {
			return nil, Deny("chaos explorer recovering")
		}
		if state.Serial < 0 || state.Serial >= 9007199254740991 || state.LastDiscover < 0 || state.LastDiscover >= 9007199254740991 {
			return nil, fmt.Errorf("invalid chaos discovery sequence")
		}
		if !state.Entered || state.Event != nil {
			return nil, Deny("enter or complete current chaos event first")
		}
		if count != 1 || wonder != 0 || energy != 0 {
			return nil, Deny("chaos exploration parameters unsupported")
		}
		if err = e.ChaosJourneyRecoverItem(actor); err != nil {
			return nil, err
		}
		if err = Spend(actor, 176052, chaosRegionConfig(state.Region).N("energy")); err != nil {
			return nil, err
		}
		state.Serial++
		state.LastDiscover = max(state.LastDiscover+1, e.Sec()*1000)
		state.Event = &ChaosJourneyExploreEvent{ID: state.Region, Discovered: state.LastDiscover}
		if state.Serial%3 == 0 {
			if err = e.chaosPVECreate(actor, state); err != nil {
				return nil, err
			}
		}
	case "executeEvent":
		if state.Entered && state.Event != nil && state.Event.ID == 100+state.Region && energy == 1 {
			fight, err = e.chaosPVEAttack(actor, state, award)
			if err != nil {
				return nil, err
			}
			break
		}
		if !state.Entered || state.Event == nil || state.Event.ID != state.Region || energy != 1 {
			return nil, Deny("chaos pending cave required")
		}
		prize, exists := specialActivities.ChaosCaves[state.Region]
		if !exists {
			return nil, Deny("chaos cave reward unavailable")
		}
		if err = e.Grant(actor, award, prize.Item, prize.Count); err != nil {
			return nil, err
		}
		buffID, er := e.chaosAwardTreasure(state, award)
		if er != nil {
			return nil, er
		}
		state.Logs = append(state.Logs, ChaosJourneyExploreLog{Created: e.Sec() * 1000, Event: state.Event.ID, Type: 3, Award: fmt.Sprintf("%d=%d", prize.Item, prize.Count)})
		if buffID > 0 {
			state.Logs[len(state.Logs)-1].BuffID = buffID
			state.Logs[len(state.Logs)-1].BuffNum = 1
		}
		if len(state.Logs) > 100 {
			state.Logs = state.Logs[len(state.Logs)-100:]
		}
		state.Score++
		state.Event = nil
	}
	if err = writePrivate(actor, chaosJourneyStateKey, state); err != nil {
		return nil, err
	}
	formation, err := e.FormationBattleTeam(actor, 1)
	if err != nil {
		return nil, err
	}
	power, hp := int64(0), int64(0)
	for _, g := range formation.Giants {
		power += g.Power
		hp += g.MaxHP
	}
	_ = hp
	power, err = e.chaosTreasurePower(actor, power)
	if err != nil {
		return nil, err
	}
	info := map[string]any{"regionId": state.Region, "curEvent": state.Event, "score": state.Score, "curHp": fmt.Sprint(state.HP), "maxHp": fmt.Sprint(state.MaxHP), "power": fmt.Sprint(power), "unlockRegionIds": chaosJourneyNextRegions(state), "buffInfoList": chaosTreasureInfo(state), "mallInfoList": []any{}}
	out := map[string]any{"playerInfo": info}
	for k, v := range fight {
		out[k] = v
	}
	info["unionId"] = Get(actor, 1052)
	info["regionPlayers"] = []any{}
	allPower := int64(0)
	for _, row := range e.Config.Tables["Giant"] {
		if Get(actor, Key(1022, row.N("tid"))) > 0 {
			allPower += Get(actor, Key(52099, row.N("tid")))
		}
	}
	info["allGiantPower"] = fmt.Sprint(allPower)
	if op == "executeEvent" {
		out["awardData"] = award
	}
	return out, nil
}
