package gameplay

import (
	"shiguang/pkg/storage"
)

const TreasureHuntingActivityID int64 = 848

type huntingState struct {
	Period, Stage, Fires int64
	DailyDay, DailyFires int64
	Indexed              []int64
	Eyes                 map[int64]int64
	Custom               map[int64]int64
}

func huntingBig(i int64) bool { return i == 14 || i == 15 || i == 20 || i == 21 }
func huntingEye(i int64) int64 {
	switch i {
	case 0:
		return 1000
	case 5:
		return 1001
	case 30:
		return 1002
	case 35:
		return 1003
	}
	return 0
}
func huntingReady(s huntingState) bool {
	seen := map[int64]bool{}
	for _, v := range s.Eyes {
		seen[v] = true
	}
	return seen[1000] && seen[1003] || seen[1001] && seen[1002]
}
func (e *Engine) huntingState(r *storage.Role) (huntingState, error) {
	s, err := readPrivate[huntingState](r, "treasure-hunting:v1")
	if err != nil {
		return s, err
	}
	period, _, _ := e.activityPeriod()
	if s.Period != period {
		s = huntingState{Period: period, Stage: 1, Indexed: []int64{}, Eyes: map[int64]int64{}, Custom: map[int64]int64{1: -1, 2: -1}}
	}
	if s.Stage < 1 || s.Stage > 100001 || s.Fires < 0 || len(s.Indexed) > 36 {
		return s, Deny("invalid hunting state")
	}
	return s, nil
}
func huntingView(s huntingState) map[string]any {
	return map[string]any{"stage": map[string]any{"stage": s.Stage, "eyeIndexToType": s.Eyes, "indexed": s.Indexed}, "custom": s.Custom}
}
func (e *Engine) TreasureHuntingSnapshot(r *storage.Role) (any, error) {
	s, err := e.huntingState(r)
	return huntingView(s), err
}
func (e *Engine) saveHunting(r *storage.Role, s huntingState) error {
	if err := writePrivate(r, "treasure-hunting:v1", s); err != nil {
		return err
	}
	r.Set(4155, s.Stage)
	r.Set(5155, huntingReady(s))
	p, err := e.activityProgress(r, 848)
	if err != nil {
		return err
	}
	p.Progress[1] = s.Fires
	return saveActivityProgress(r, 848, p)
}
func (e *Engine) TreasureHuntingProject(r *storage.Role) error {
	if Get(r, Key(2004, 5052)) == 0 {
		return nil
	}
	s, err := e.huntingState(r)
	if err != nil {
		return err
	}
	return e.saveHunting(r, s)
}
func (e *Engine) TreasureHuntingCondition(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 5052)) == 0 || !e.activityOpen() {
		return 0, nil
	}
	s, err := e.huntingState(r)
	if err != nil {
		return 0, err
	}
	if huntingReady(s) {
		return 1, nil
	}
	return 0, nil
}
func (e *Engine) TreasureHunting(r *storage.Role, op string, args map[string]int64) (any, error) {
	if _, err := e.genericDefinition(r, 848); err != nil {
		return nil, err
	}
	if !e.activityOpen() {
		return nil, Deny("hunting closed")
	}
	s, err := e.huntingState(r)
	if err != nil {
		return nil, err
	}
	award := NewAward()
	rewards := map[int64]int64{}
	eye, big := int64(0), int64(-1)
	switch op {
	case "custom":
		stage, index := args["stage"], args["index"]
		if stage < s.Stage || stage > 2 || index < 0 || index >= int64(len(activityRewardPools["hunting.big"])) {
			return nil, Deny("invalid hunting choice")
		}
		s.Custom[stage] = index
	case "fire":
		if s.Stage <= 2 && s.Custom[s.Stage] < 0 {
			return nil, Deny("choose hunting award first")
		}
		if huntingReady(s) {
			return nil, Deny("claim prepared hunting stage")
		}
		remaining := []int64{}
		seen := map[int64]bool{}
		for _, i := range s.Indexed {
			seen[i] = true
		}
		for i := int64(0); i < 36; i++ {
			if !huntingBig(i) && !seen[i] {
				remaining = append(remaining, i)
			}
		}
		if len(remaining) == 0 || s.Fires >= 100000 {
			return nil, Deny("hunting limit")
		}
		if err = Spend(r, 142102, huntingStage(s.Stage).Cost); err != nil {
			return nil, err
		}
		n, er := randomBelow(int64(len(remaining)))
		if er != nil {
			return nil, er
		}
		hit := remaining[n]
		s.Indexed = append(s.Indexed, hit)
		s.Fires++
		day := (e.Sec() + 28800) / 86400
		if s.DailyDay != day {
			s.DailyDay, s.DailyFires = day, 0
		}
		s.DailyFires++
		eye = huntingEye(hit)
		if eye != 0 {
			s.Eyes[hit] = eye
		}
		rewards[hit] = 1
		common, _ := activityPoolPrize("hunting.common", 0)
		if err = e.Grant(r, award, common.Item, common.Count); err != nil {
			return nil, err
		}
		if err = e.Grant(r, award, 142101, 1); err != nil {
			return nil, err
		}
	case "pass":
		if !huntingReady(s) {
			return nil, Deny("hunting pair not ready")
		}
		choice := huntingStage(s.Stage).BigIndex
		if s.Stage <= 2 {
			choice = s.Custom[s.Stage]
			if choice < 0 {
				return nil, Deny("choose hunting award first")
			}
		}
		seen := map[int64]bool{}
		for _, i := range s.Indexed {
			seen[i] = true
		}
		for i := int64(0); i < 36; i++ {
			if !seen[i] && !huntingBig(i) {
				rewards[i] = 1
				common, _ := activityPoolPrize("hunting.common", 0)
				if err = e.Grant(r, award, common.Item, common.Count); err != nil {
					return nil, err
				}
			}
		}
		prize, er := activityPoolPrize("hunting.big", choice)
		if er != nil {
			return nil, er
		}
		if err = e.Grant(r, award, prize.Item, prize.Count); err != nil {
			return nil, err
		}
		big = 14
		s.Stage++
		s.Indexed = []int64{}
		s.Eyes = map[int64]int64{}
	default:
		return nil, Deny("unknown hunting operation")
	}
	if err = e.saveHunting(r, s); err != nil {
		return nil, err
	}
	return map[string]any{"eyeType": eye, "big": big, "rewards": rewards, "awardData": award}, nil
}
func (e *Engine) TreasureHuntingUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 848); err != nil {
		return err
	}
	threshold := e.Config.Constants.N("TREASURE_HUNTING_SKIP_ANIM_COUNT")
	if id == 2155 {
		threshold = e.Config.Constants.N("TREASURE_HUNTING_AUTO_COUNT")
	} else if id != 1155 {
		return Deny("invalid hunting preference")
	}
	if value < 0 || value > 1 || value == 1 && Get(r, Key(13005, 142101)) < threshold {
		return Deny("hunting preference locked")
	}
	r.Set(id, value)
	return nil
}
