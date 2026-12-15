package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

const SeaTreasureActivityID int64 = 832
const seaTreasureKey = "sea-treasure:v1"

type SeaTreasureSelect struct {
	RoundCfgID int64 `json:"roundCfgId"`
	SlotIndex  int64 `json:"slotIndex"`
	ItemIndex  int64 `json:"itemIndex"`
}
type seaTreasureReceipt struct {
	Sequence               int64
	Operation, Fingerprint string
	Reply                  json.RawMessage
}
type seaTreasureState struct {
	Period, Round, Pos, Draws, Double, Loops int64
	WeeklyDraws                              int64
	Day, DailyDraws                          int64
	Selected                                 [4]int64
	Remaining                                [4]int64
	Receipts                                 map[string]seaTreasureReceipt
}

func seaTreasureDefinition() ActivityDefinition {
	return activityDefinitionByID(SeaTreasureActivityID)
}
func (e *Engine) seaTreasureState(r *storage.Role) (*seaTreasureState, error) {
	st, err := readPrivate[*seaTreasureState](r, seaTreasureKey)
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if st == nil {
		st = &seaTreasureState{Period: start, Round: 1, Selected: [4]int64{-1, -1, 0, 0}, Remaining: [4]int64{1, 1, 1, 1}, Receipts: map[string]seaTreasureReceipt{}}
	}
	if st.Period != start {
		st.Period = start
		st.WeeklyDraws = 0
	}
	day := (e.Sec()+28800)/86400
	if st.Day != day { st.Day, st.DailyDraws = day, 0 }
	if st.Receipts == nil {
		st.Receipts = map[string]seaTreasureReceipt{}
	}
	for nonce := range st.Receipts {
		if !SeaTreasureNonceLive(nonce, e.Sec()) {
			delete(st.Receipts, nonce)
		}
	}
	if st.Round < 1 || st.Pos < 0 || st.Pos >= 24 || st.Draws < 0 || st.Draws > 9007199254740990 || st.WeeklyDraws < 0 || st.WeeklyDraws > 100000 || st.Double < 0 || st.Double > 1 {
		return nil, Deny("invalid sea treasure progress")
	}
	for i := range st.Remaining {
		if st.Remaining[i] < 0 || st.Remaining[i] > 1 || st.Selected[i] < -1 || st.Selected[i] >= int64(len(seaTreasureBig[i])) || (i >= 2 && st.Selected[i] != 0) {
			return nil, Deny("invalid sea treasure prize state")
		}
	}
	return st, nil
}

// Nonces carry a server-issued creation time. Expired identities are rejected,
// so removing their receipts never makes an old identity chargeable again.
func SeaTreasureNonceLive(nonce string, now int64) bool {
	if len(nonce) != 48 {
		return false
	}
	created, err := strconv.ParseInt(nonce[:16], 16, 64)
	return err == nil && created > 0 && created <= now && now-created < 8*86400
}
func (e *Engine) SeaTreasureProject(r *storage.Role) error {
	if Get(r, Key(2004, 8028)) == 0 {
		return nil
	}
	st, err := e.seaTreasureState(r)
	if err != nil {
		return err
	}
	r.Set(Key(1328, SeaTreasureActivityID), st.Draws)
	return nil
}
func (e *Engine) SeaTreasureSetting(r *storage.Role, id, value int64) error {
	kind := id % 100000
	if id/100000 != SeaTreasureActivityID || (kind != 2328 && kind != 3328 && kind != 4328) || value < 0 || value > 1 || Get(r, Key(2004, 8028)) == 0 {
		return Deny("invalid sea treasure setting")
	}
	st, err := e.seaTreasureState(r)
	if err != nil {
		return err
	}
	if value == 1 && ((kind == 2328 && st.Draws < 3) || ((kind == 3328 || kind == 4328) && st.Draws < 5)) {
		return Deny("sea treasure setting locked")
	}
	r.Set(id, value)
	return nil
}

var seaTreasureBig = func() [4][]ActivityPrize {
	var slots [4][]ActivityPrize
	for i := range slots {
		for _, row := range activityRewardPools[fmt.Sprintf("sea.slot%d", i)] {
			slots[i] = append(slots[i], row.Rewards[0])
		}
	}
	return slots
}()

func seaTreasurePools(st *seaTreasureState) []any {
	slots := []any{}
	for i, options := range seaTreasureBig {
		opts := []any{}
		for _, v := range options {
			opts = append(opts, map[string]any{"reward": fmt.Sprintf("%d=%d", v.Item, v.Count), "unlocked": true})
		}
		slots = append(slots, map[string]any{"slotIndex": i, "optional": len(options) > 1, "limitOptional": i < 2, "selectedIndex": st.Selected[i], "totalTimes": 1, "remainTimes": st.Remaining[i], "rewardOptions": opts})
	}
	return []any{map[string]any{"roundCfgId": 1, "slots": slots}}
}
func seaTreasurePlayer(st *seaTreasureState) any {
	return map[string]any{"activityId": SeaTreasureActivityID, "round": st.Round, "pos": st.Pos, "doubleRewardTimes": st.Double}
}
func seaTreasureCell(pos int64) ActivityPrize {
	if pos == 0 || pos == 6 || pos == 18 {
		return ActivityPrize{}
	}
	if pos%8 == 0 {
		return ActivityPrize{105002, 1}
	}
	if pos%5 == 0 {
		return ActivityPrize{110065, 1}
	}
	return ActivityPrize{105003, 1}
}
func (e *Engine) seaTreasureRoll(r *storage.Role, st *seaTreasureState) (any, error) {
	if st.WeeklyDraws >= 100000 || st.Draws >= 9007199254740990 {
		return nil, Deny("sea treasure weekly exploration limit")
	}
	if err := Spend(r, 105001, 1); err != nil {
		return nil, err
	}
	die, err := randomBelow(6)
	if err != nil {
		return nil, err
	}
	die++
	pass := st.Pos+die >= 24
	st.Pos = (st.Pos + die) % 24
	st.Draws++
	st.WeeklyDraws++
	st.DailyDraws++
	cell, bonus := NewAward(), NewAward()
	var hit any
	event := int64(0)
	if st.Pos == 6 || st.Pos == 18 {
		roll, er := randomBelow(2)
		if er != nil {
			return nil, er
		}
		event = roll + 1
		if event == 1 {
			st.Double = 1
		} else if er = e.Grant(r, cell, 105001, 1); er != nil {
			return nil, er
		}
	} else {
		v := seaTreasureCell(st.Pos)
		if v.Item > 0 {
			count := v.Count
			if st.Double > 0 {
				count *= 2
				st.Double = 0
			}
			if err = e.Grant(r, cell, v.Item, count); err != nil {
				return nil, err
			}
		}
	}
	if err = e.Grant(r, cell, 105005, 1); err != nil {
		return nil, err
	}
	if pass {
		if err = e.Grant(r, bonus, 105003, 3); err != nil {
			return nil, err
		}
		available := []int{}
		for i, n := range st.Remaining {
			if n > 0 {
				available = append(available, i)
			}
		}
		if len(available) == 0 {
			return nil, Deny("empty sea treasure prize pool")
		}
		pick, er := randomBelow(int64(len(available)))
		if er != nil {
			return nil, er
		}
		slot := available[pick]
		choice := st.Selected[slot]
		if choice < 0 || choice >= int64(len(seaTreasureBig[slot])) {
			return nil, Deny("select sea treasure prize first")
		}
		v := seaTreasureBig[slot][choice]
		award := NewAward()
		if err = e.Grant(r, award, v.Item, v.Count); err != nil {
			return nil, err
		}
		hit = map[string]any{"roundCfgId": 1, "slotIndex": slot, "reward": award}
		st.Remaining[slot]--
		st.Round++
		remain := int64(0)
		for _, n := range st.Remaining {
			remain += n
		}
		if remain == 0 {
			st.Remaining = [4]int64{1, 1, 1, 1}
			st.Loops++
		}
	}
	return map[string]any{"dice": die, "landStep": map[string]any{"pos": st.Pos, "passStart": pass, "eventType": event, "cellReward": cell, "passStartReward": bonus, "bigRewardHit": hit}}, nil
}

// Operations are transactional even for direct Engine callers. Per-session
// sequence receipts reject stale/reused commands and replay the latest response.
func (e *Engine) SeaTreasure(r *storage.Role, activity int64, op, nonce string, sequence int64, selects []SeaTreasureSelect) (any, error) {
	if activity != SeaTreasureActivityID || Get(r, Key(2004, 8028)) == 0 {
		return nil, Deny("sea treasure unavailable")
	}
	_, end, show := e.activityPeriod()
	if e.Sec() >= show {
		return nil, Deny("sea treasure closed")
	}
	if op != "enter" && e.Sec() >= end {
		return nil, Deny("sea treasure exploration closed")
	}
	c := songAutoClone(r)
	st, err := e.seaTreasureState(c)
	if err != nil {
		return nil, err
	}
	if op == "enter" {
		c.Set(Key(1328, activity), st.Draws)
		if err = writePrivate(c, seaTreasureKey, st); err != nil {
			return nil, err
		}
		*r = *c
		return map[string]any{"player": seaTreasurePlayer(st), "bigRewardPools": seaTreasurePools(st)}, nil
	}
	if !SeaTreasureNonceLive(nonce, e.Sec()) || sequence <= 0 || sequence > 9007199254740991 {
		return nil, Deny("invalid sea treasure request identity")
	}
	raw, _ := json.Marshal(selects)
	fingerprint := string(raw)
	if receipt, ok := st.Receipts[nonce]; ok {
		if sequence < receipt.Sequence {
			return nil, Deny("stale sea treasure request")
		}
		if sequence == receipt.Sequence {
			if op != receipt.Operation || fingerprint != receipt.Fingerprint {
				return nil, Deny("reused sea treasure request")
			}
			var out any
			if err = json.Unmarshal(receipt.Reply, &out); err != nil {
				return nil, err
			}
			return out, nil
		}
	} else if len(st.Receipts) >= 512 {
		return nil, Deny("sea treasure recent session limit")
	}
	var out any
	switch op {
	case "selectBigReward":
		if len(selects) < 1 || len(selects) > 4 {
			return nil, Deny("invalid sea treasure selections")
		}
		next := st.Selected
		seen := map[int64]bool{}
		for _, v := range selects {
			if v.RoundCfgID != 1 || v.SlotIndex < 0 || v.SlotIndex >= 2 || v.ItemIndex < 0 || v.ItemIndex >= 2 || seen[v.SlotIndex] {
				return nil, Deny("invalid sea treasure prize selection")
			}
			seen[v.SlotIndex] = true
			if st.Remaining[0] < 1 || st.Remaining[1] < 1 {
				return nil, Deny("sea treasure selection group already drawn")
			}
			next[v.SlotIndex] = v.ItemIndex
		}
		if next[0] >= 0 && next[0] == next[1] {
			return nil, Deny("duplicate sea treasure group reward")
		}
		st.Selected = next
		out = map[string]any{"bigRewardPools": seaTreasurePools(st)}
	case "explore", "oneKeyExplore":
		if len(selects) != 0 {
			return nil, Deny("unexpected sea treasure choices")
		}
		if st.Selected[0] < 0 || st.Selected[1] < 0 {
			return nil, Deny("select sea treasure prizes first")
		}
		if op == "oneKeyExplore" && st.Draws < 5 {
			return nil, Deny("one key exploration locked")
		}
		results := []any{}
		round := st.Round
		for i := 0; i < 24; i++ {
			result, er := e.seaTreasureRoll(c, st)
			if er != nil {
				return nil, er
			}
			results = append(results, result)
			if op == "explore" || st.Round > round {
				break
			}
		}
		out = map[string]any{"player": seaTreasurePlayer(st)}
		if op == "explore" {
			out.(map[string]any)["result"] = results[0]
		} else {
			out.(map[string]any)["results"] = results
		}
	default:
		return nil, Deny("unknown sea treasure operation")
	}
	reply, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	st.Receipts[nonce] = seaTreasureReceipt{sequence, op, fingerprint, reply}
	if err = writePrivate(c, seaTreasureKey, st); err != nil {
		return nil, err
	}
	c.Set(Key(1328, activity), st.Draws)
	*r = *c
	return out, nil
}
