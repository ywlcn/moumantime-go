package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const FairyRabbitActivityID int64 = 846

type fairyRabbitState struct {
	Period, Floor, Display, Cuts int64
	Left                         []int64
	Choices                      map[int64]int64
}

func rabbitCircle(i int64) int64 { x, y := i%6, i/6; return 3 - min(x, y, 5-x, 5-y) }
func rabbitEye(i int64) bool     { return i == 0 || i == 7 || i == 14 }
func rabbitFresh() []int64 {
	v := []int64{}
	for i := int64(0); i < 36; i++ {
		v = append(v, i)
	}
	return v
}
func (e *Engine) rabbitState(r *storage.Role) (fairyRabbitState, error) {
	s, err := readPrivate[fairyRabbitState](r, "fairy-rabbit:v1")
	if err != nil {
		return s, err
	}
	p, _, _ := e.activityPeriod()
	if s.Period != p {
		s = fairyRabbitState{Period: p, Floor: 1, Display: 1, Left: rabbitFresh(), Choices: map[int64]int64{}}
	}
	if s.Floor < 1 || s.Floor > 3 || s.Cuts < 0 || s.Display < 1 || len(s.Left) > 36 {
		return s, Deny("invalid rabbit state")
	}
	if s.Choices == nil {
		s.Choices = map[int64]int64{}
	}
	return s, nil
}
func rabbitView(s fairyRabbitState) map[string]any {
	groups := []any{}
	round := int64(0)
	for c := int64(1); c <= 3; c++ {
		list := []int64{}
		for _, i := range s.Left {
			if rabbitCircle(i) == c {
				list = append(list, i)
			}
		}
		if len(list) > 0 {
			round = c
		}
		groups = append(groups, map[string]any{"round": c, "baseList": list})
	}
	choices := []any{}
	for f := int64(1); f <= 3; f++ {
		if i, ok := s.Choices[f]; ok {
			choices = append(choices, map[string]any{"floor": f, "selectIndex": int64(0), "rewardIndex": i})
		}
	}
	return map[string]any{"floor": s.Floor, "displayFloor": s.Display, "round": round, "baseListDataList": groups, "selectRewardData": choices}
}
func (e *Engine) saveRabbit(r *storage.Role, s fairyRabbitState) error {
	if err := writePrivate(r, "fairy-rabbit:v1", s); err != nil {
		return err
	}
	r.Set(Key(3337, 846), s.Floor)
	r.Set(Key(4337, 846), s.Cuts)
	p, err := e.activityProgress(r, 846)
	if err != nil {
		return err
	}
	p.Progress[1] = s.Cuts
	return saveActivityProgress(r, 846, p)
}
func (e *Engine) FairyRabbitProject(r *storage.Role) error {
	if Get(r, Key(2004, 8035)) == 0 {
		return nil
	}
	s, err := e.rabbitState(r)
	if err != nil {
		return err
	}
	return e.saveRabbit(r, s)
}
func (e *Engine) FairyRabbit(r *storage.Role, op string, args map[string]int64) (any, error) {
	if _, err := e.genericDefinition(r, 846); err != nil {
		return nil, err
	}
	if !e.activityOpen() && op != "enter" {
		return nil, Deny("rabbit closed")
	}
	s, err := e.rabbitState(r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	switch op {
	case "enter":
	case "selectBigReward":
		f, slot, index := args["floor"], args["index"], args["id"]
		if f < s.Floor || f > 3 || slot != 0 || index < 0 || index >= int64(len(activityRewardPools["rabbit.big"])) {
			return nil, Deny("invalid rabbit selection")
		}
		s.Choices[f] = index
	case "draw", "drawAll":
		choice, ok := s.Choices[s.Floor]
		if !ok {
			return nil, Deny("choose rabbit reward first")
		}
		if op == "drawAll" && s.Cuts < 10 {
			return nil, Deny("rabbit auto cut locked")
		}
		if s.Cuts > 100000 {
			return nil, Deny("rabbit period limit")
		}
		targets := []int64{}
		awards := []*Award{}
		first := NewAward()
		outer, middle := int64(0), int64(0)
		for step := 0; step < 36; step++ {
			round := int64(0)
			for _, i := range s.Left {
				round = max(round, rabbitCircle(i))
			}
			eligible := []int64{}
			for _, i := range s.Left {
				if rabbitCircle(i) == round {
					eligible = append(eligible, i)
				}
			}
			if len(eligible) == 0 {
				return nil, Deny("rabbit board empty")
			}
			if err = Spend(r, 101000, 1); err != nil {
				return nil, err
			}
			n, er := randomBelow(int64(len(eligible)))
			if er != nil {
				return nil, er
			}
			hit := eligible[n]
			removed := []int64{hit}
			if rabbitEye(hit) {
				if round == 3 {
					outer = 1
				}
				if round == 2 {
					middle = 1
				}
				for _, i := range s.Left {
					if i != hit && rabbitCircle(i) == round {
						removed = append(removed, i)
					}
				}
			}
			keep := []int64{}
			for _, i := range s.Left {
				gone := false
				for _, j := range removed {
					if i == j {
						gone = true
						break
					}
				}
				if !gone {
					keep = append(keep, i)
				}
			}
			s.Left = keep
			s.Cuts++
			for _, i := range removed {
				award := NewAward()
				common, _ := activityPoolPrize("rabbit.common", 0)
				if err = e.Grant(r, award, common.Item, common.Count); err != nil {
					return nil, err
				}
				targets = append(targets, i)
				awards = append(awards, award)
			}
			if len(s.Left) == 0 {
				prize, er := activityPoolPrize("rabbit.big", choice)
				if er != nil {
					return nil, er
				}
				if err = e.Grant(r, first, prize.Item, prize.Count); err != nil {
					return nil, err
				}
				s.Floor = min(s.Floor+1, 3)
				s.Display++
				s.Left = rabbitFresh()
				break
			}
			if op == "draw" {
				break
			}
		}
		out["targetIdxList"] = targets
		out["targetAwardList"] = awards
		out["firstBigAwardData"] = first
		out["bigAwardData"] = NewAward()
		out["outerAdvance"] = outer
		out["middleAdvance"] = middle
	default:
		return nil, Deny("unknown rabbit operation")
	}
	if err = e.saveRabbit(r, s); err != nil {
		return nil, err
	}
	out["playerData"] = rabbitView(s)
	return out, nil
}
func (e *Engine) FairyRabbitUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 846); err != nil {
		return err
	}
	if id/100000 != 846 || value < 0 || value > 1 {
		return Deny("invalid rabbit preference")
	}
	s, err := e.rabbitState(r)
	if err != nil {
		return err
	}
	threshold := int64(5)
	if id%100000 == 2337 {
		threshold = 10
	} else if id%100000 != 1337 {
		return Deny("unknown rabbit preference")
	}
	if value == 1 && s.Cuts < threshold {
		return Deny(fmt.Sprintf("rabbit preference needs %d cuts", threshold))
	}
	r.Set(id, value)
	return nil
}
