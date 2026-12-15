package gameplay

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

type joyLifeBreakLedger struct{ Period, Attempts, LastAttemptMS int64 }

func (e *Engine) JoyLifeStateUpgrade(actor *storage.Role, activityID int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life outside active period")
	}
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, err
	}
	if err = e.joyLifeSettle(p); err != nil {
		return nil, err
	}
	current := e.joyLifeStateRow(p.StateID)
	var next gameconfig.Row
	for _, r := range e.Config.Tables["JoylifeState"] {
		if r.N("activity_type") == 220 && r.N("id") > p.StateID && (next == nil || r.N("id") < next.N("id")) {
			next = r
		}
	}
	if next == nil {
		return nil, Deny("joy life already at maximum state")
	}
	cost, _ := strconv.ParseInt(fmt.Sprint(current["needItem"]), 10, 64)
	if cost <= 0 || p.Practice < cost {
		return nil, Deny("insufficient practice")
	}
	ledger, err := readPrivate[*joyLifeBreakLedger](actor, "joy-life:break:v1")
	if err != nil {
		return nil, err
	}
	if ledger == nil || ledger.Period != start {
		ledger = &joyLifeBreakLedger{Period: start}
	}
	// Requests contain no expected state or nonce; one actual attempt per second
	// prevents concurrent duplicate requests from consuming multiple states.
	if ledger.LastAttemptMS == e.joyLifeNowMS() {
		return nil, Deny("state attempt already processed")
	}
	rate := int64(1000)
	if current.N("stateType") != next.N("stateType") {
		for _, con := range joyLifePairs(fmt.Sprint(current["consumeItem"]), "|", "=") {
			m := joyLifePVE(p).Missions[con[0]]
			done := m != nil && m.Finish
			if m != nil {
				for _, g := range m.Grids {
					if g.EventID == con[1] && g.FinishStatus == 2 {
						done = true
					}
				}
			}
			if !done {
				return nil, Deny("promotion event incomplete")
			}
		}
		_, power := e.joyLifeProperty(p)
		low, _ := strconv.ParseInt(fmt.Sprint(current["minXianLi"]), 10, 64)
		high, _ := strconv.ParseInt(fmt.Sprint(current["needXianLi"]), 10, 64)
		if power <= low {
			return nil, Deny("insufficient promotion power")
		}
		if high > low && power < high {
			rate = (power - low) * 1000 / (high - low)
		}
	}
	ledger.Attempts++
	ledger.LastAttemptMS = e.joyLifeNowMS()
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d/%d", actor.Account, start, p.StateID, ledger.Attempts)))
	success := int64(binary.LittleEndian.Uint64(hash[:8])%1000) < rate
	spent := cost
	if success {
		p.StateID = next.N("id")
	} else {
		// Original loss parameter is unavailable. Local loss: 20% of current cap.
		spent = max(int64(1), cost/5)
		p.LastBreakFailMS = e.joyLifeNowMS()
	}
	p.Practice -= spent
	prop, _ := e.joyLifeProperty(p)
	pending := any(map[string]any{"equipmentId": int64(0)})
	if f := joyLifeForge(p); f.Pending != nil {
		pending = f.Pending
	}
	out := map[string]any{"result": success, "stateId": p.StateID, "practiceVal": p.Practice, "practiceSpeed": e.joyLifePracticeSpeed(p), "breakFailTime": p.LastBreakFailMS, "tripodEquipment": pending, "attrList": prop["attrList"], "subPracticeVal": spent}
	if err = writePrivate(actor, "joy-life:break:v1", ledger); err != nil {
		return nil, err
	}
	return out, writePrivate(actor, joyLifeStateKey, p)
}
