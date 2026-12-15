package gameplay

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type territoryTreasureSlot struct {
	Index  int64  `json:"index"`
	Reward *Award `json:"reward"`
}
type territoryTreasureState struct {
	Period, Stage, Round, Draws, WeeklyDraws, Completed, Special int64
	Slots                                                        []territoryTreasureSlot
	Choices                                                      map[int64]int64
	Receipts                                                     map[string]seaTreasureReceipt
}

func (e *Engine) territoryTreasureState(r *storage.Role) (*territoryTreasureState, error) {
	s, err := readPrivate[*territoryTreasureState](r, "union-area-war:treasure-v1")
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	if s == nil {
		s = &territoryTreasureState{Period: p, Stage: 1, Round: 1, Special: -1, Slots: []territoryTreasureSlot{}, Choices: map[int64]int64{}, Receipts: map[string]seaTreasureReceipt{}}
	}
	if s.Period != p {
		s.Period = p
		s.WeeklyDraws = 0
	}
	if s.Choices == nil || s.Receipts == nil || s.Stage < 1 || s.Stage > 9 || s.Round < 1 || s.Draws < 0 || s.Draws > 9007199254740000 || s.Special < -1 || s.Special > 8 {
		return nil, Deny("invalid territory treasure state")
	}
	for nonce := range s.Receipts {
		if !SeaTreasureNonceLive(nonce, e.Sec()) {
			delete(s.Receipts, nonce)
		}
	}
	return s, nil
}
func territoryTreasureView(s *territoryTreasureState) map[string]any {
	return map[string]any{"stage": s.Stage, "optionalRound": s.Round, "openCount": s.Completed, "totalOpenCount": s.Draws, "mergerCount": 0, "unlockInfo": s.Slots}
}

// Local rules: permanent nine-floor board, nine sealed positions per floor,
// uniformly selected exit; 10 copper per opening, 1 copper ordinary reward,
// 5 copper exit reward, chosen flower after floor nine. No paid entitlement.
func (e *Engine) UnionAreaWarTreasure(shared, actor *storage.Role, players map[string]*storage.Role, op, nonce string, sequence int64, args gameconfig.Row) (any, error) {
	if _, err := e.UnionAreaWarReports(shared, actor, players, "group_count", gameconfig.Row{"activityId": args.N("activityId")}); err != nil {
		return nil, err
	}
	s, err := e.territoryTreasureState(actor)
	if err != nil {
		return nil, err
	}
	switch op {
	case "treasureInfo":
		return territoryTreasureView(s), nil
	case "optionalInfo":
		rows := []any{}
		for round := int64(1); round <= 100; round++ {
			index := int64(-1)
			if v, ok := s.Choices[round]; ok {
				index = v
			}
			rows = append(rows, map[string]any{"round": round, "index": index})
		}
		return map[string]any{"optional": rows}, nil
	case "draw", "optional":
	default:
		return nil, Deny("unknown territory treasure operation")
	}
	if !SeaTreasureNonceLive(nonce, e.Sec()) || sequence < 1 || sequence > 9007199254740991 {
		return nil, Deny("expired territory treasure request")
	}
	raw, _ := json.Marshal(args)
	fingerprint := string(raw)
	if prev, ok := s.Receipts[nonce]; ok {
		if sequence < prev.Sequence {
			return nil, Deny("stale territory treasure request")
		}
		if sequence == prev.Sequence {
			if op != prev.Operation || fingerprint != prev.Fingerprint {
				return nil, Deny("territory request changed")
			}
			var out any
			err = json.Unmarshal(prev.Reply, &out)
			return out, err
		}
	} else if len(s.Receipts) >= 512 {
		return nil, Deny("territory session limit")
	}
	_, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		return nil, Deny("territory treasure is in settlement")
	}
	var out map[string]any
	if op == "optional" {
		round, index := args.N("round"), args.N("index")
		if round < s.Round || round > 100 || index < 0 || index > 1 {
			return nil, Deny("invalid territory treasure choice")
		}
		s.Choices[round] = index
		out = map[string]any{}
	} else {
		idx, level := args.N("idx"), args.N("level")
		if idx < 0 || idx > 8 || level != s.Stage || s.WeeklyDraws >= 100000 {
			return nil, Deny("invalid territory treasure opening")
		}
		for _, v := range s.Slots {
			if v.Index == idx {
				return nil, Deny("territory treasure slot already open")
			}
		}
		chosen, ok := s.Choices[s.Round]
		if s.Stage == 9 && s.Round <= 100 && !ok {
			return nil, Deny("choose territory round reward first")
		}
		if s.Special < 0 {
			v, er := rand.Int(rand.Reader, big.NewInt(9))
			if er != nil {
				return nil, er
			}
			s.Special = v.Int64()
		}
		if err = Spend(actor, 101000, 10); err != nil {
			return nil, err
		}
		reward := NewAward()
		special := idx == s.Special
		count := int64(1)
		if special {
			count = 5
		}
		if err = e.Grant(actor, reward, 101000, count); err != nil {
			return nil, err
		}
		s.Draws++
		s.WeeklyDraws++
		var bigReward *Award
		if special {
			s.Stage++
			s.Special = -1
			s.Slots = []territoryTreasureSlot{}
			if s.Stage > 9 {
				bigReward = NewAward()
				tid := int64(110065)
				if s.Round <= 100 && chosen == 1 {
					tid = 110066
				}
				if err = e.Grant(actor, bigReward, tid, 1); err != nil {
					return nil, err
				}
				s.Stage = 1
				s.Round++
				s.Completed++
			}
		} else {
			s.Slots = append(s.Slots, territoryTreasureSlot{idx, reward})
		}
		out = territoryTreasureView(s)
		out["reward"] = reward
		out["special"] = special
		if bigReward != nil {
			out["bigReward"] = bigReward
		}
	}
	reply, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	s.Receipts[nonce] = seaTreasureReceipt{Sequence: sequence, Operation: op, Fingerprint: fingerprint, Reply: reply}
	if err = writePrivate(actor, "union-area-war:treasure-v1", s); err != nil {
		return nil, err
	}
	return out, nil
}

func territoryTreasureConfig() (floors, choices []any) {
	floors = []any{}
	choices = []any{}
	for i := 1; i <= 9; i++ {
		floors = append(floors, map[string]any{"floor": i, "consume": "101000=10", "rewards": "101000=1,1", "specialReward": "101000=5"})
	}
	for i := 1; i <= 100; i++ {
		choices = append(choices, map[string]any{"round": i, "optionalRewards": "110065=1;110066=1"})
	}
	return
}
func territoryTreasureParams(v map[string]string) {
	v["UNION_AREA_WAR_DESERT_FLOOR_PARAM"] = "110065=1,1"
	v["UNION_AREA_WAR_DESERT_MERGE_PARAM"] = "101000=10"
	v["UNION_AREA_JUMP_UNLOCK_COUNT"] = fmt.Sprint(10)
	v["UNION_AREA_MULTIPLE_UNLOCK_COUNT"] = fmt.Sprint(1)
}
