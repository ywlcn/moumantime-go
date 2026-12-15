package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

const KyotoActivityID int64 = 845

func (e *Engine) KyotoUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 845); err != nil {
		return err
	}
	if id/100000 != 845 {
		return Deny("invalid kyoto preference scope")
	}
	base := id % 100000
	if base == 5183 {
		if value <= 0 || value > e.Sec()+300 {
			return Deny("invalid shop visit time")
		}
		r.Set(id, e.Sec())
		return nil
	}
	if base != 2183 && base != 3183 && base != 4183 || value < 0 || value > 1 {
		return Deny("invalid kyoto preference")
	}
	if base == 2183 && value == 1 {
		s, err := e.kyotoState(r)
		if err != nil {
			return err
		}
		if s.Kills < 10 {
			return Deny("kyoto batch locked")
		}
	}
	r.Set(id, value)
	return nil
}

type KyotoMonster struct {
	ID       int64 `json:"id" msgpack:"id"`
	UniqueID int64 `json:"uniqueId" msgpack:"uniqueId"`
	Pos      int64 `json:"pos" msgpack:"pos"`
	HP       int64 `json:"hp" msgpack:"hp"`
}
type KyotoChoice struct {
	ID       int64 `json:"id" msgpack:"id"`
	RewardID int64 `json:"rewardId" msgpack:"rewardId"`
}
type KyotoCount struct {
	ID       int64 `json:"id" msgpack:"id"`
	FightCnt int64 `json:"fightCnt" msgpack:"fightCnt"`
}
type KyotoChosen struct {
	ID        int64 `json:"id" msgpack:"id"`
	RewardID  int64 `json:"rewardId" msgpack:"rewardId"`
	ChooseCnt int64 `json:"chooseCnt" msgpack:"chooseCnt"`
}
type KyotoArea struct {
	ID            int64          `json:"id" msgpack:"id"`
	CanReset      bool           `json:"canReset" msgpack:"canReset"`
	CanChoose     bool           `json:"canChoose" msgpack:"canChoose"`
	BigKillCnt    int64          `json:"bigKillCnt" msgpack:"bigKillCnt"`
	Reward        string         `json:"reward" msgpack:"reward"`
	ChooseMonster []KyotoCount   `json:"chooseMonster" msgpack:"chooseMonster"`
	FightMonster  []KyotoMonster `json:"fightMonster" msgpack:"fightMonster"`
	Award         []KyotoChosen  `json:"award" msgpack:"award"`
	ChooseReward  []KyotoChoice  `json:"chooseReward" msgpack:"chooseReward"`
}
type kyotoState struct {
	Period, Kills, Score, Shots, Round int64
	DailyDay, DailyShots               int64
	Area                               KyotoArea
	Earned                             *Award
}

func kyotoFresh(round int64) KyotoArea {
	a := KyotoArea{ID: 1, CanChoose: true, ChooseMonster: []KyotoCount{}, FightMonster: []KyotoMonster{}, Award: []KyotoChosen{}, ChooseReward: []KyotoChoice{}}
	for i := int64(0); i < 3; i++ {
		a.ChooseMonster = append(a.ChooseMonster, KyotoCount{ID: 101 + i})
		a.FightMonster = append(a.FightMonster, KyotoMonster{ID: 101 + i, UniqueID: round*3 + i + 1, Pos: i + 1, HP: 3})
	}
	return a
}
func (e *Engine) kyotoState(r *storage.Role) (kyotoState, error) {
	s, err := readPrivate[kyotoState](r, "kyoto:v1")
	if err != nil {
		return s, err
	}
	p, _, _ := e.activityPeriod()
	if s.Period != p {
		s = kyotoState{Period: p, Round: 1, Area: kyotoFresh(1), Earned: NewAward()}
	}
	if s.Round <= 0 || s.Kills < 0 || s.Score < 0 || s.Shots < 0 || s.Area.ID != 1 || len(s.Area.FightMonster) > 3 {
		return s, Deny("invalid kyoto state")
	}
	if s.Earned == nil {
		s.Earned = NewAward()
	}
	return s, nil
}
func (e *Engine) saveKyoto(r *storage.Role, s kyotoState) error {
	if s.Kills < 10 {
		r.Set(Key(2183, 845), false)
	}
	if err := writePrivate(r, "kyoto:v1", s); err != nil {
		return err
	}
	r.Set(6183, s.Kills)
	r.Set(7183, s.Score)
	p, err := e.activityProgress(r, 845)
	if err != nil {
		return err
	}
	p.Progress[1] = s.Shots
	return saveActivityProgress(r, 845, p)
}
func (e *Engine) KyotoProject(r *storage.Role) error {
	if Get(r, Key(2004, 5151)) == 0 {
		return nil
	}
	s, err := e.kyotoState(r)
	if err != nil {
		return err
	}
	return e.saveKyoto(r, s)
}
func (e *Engine) KyotoView(r *storage.Role) (any, error) {
	s, err := e.kyotoState(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"areaData": []KyotoArea{s.Area}, "killCnt": s.Kills, "score": s.Score}, nil
}
func (e *Engine) Kyoto(r *storage.Role, op string, area, cnt int64, reward string) (any, error) {
	if _, err := e.genericDefinition(r, 845); err != nil {
		return nil, err
	}
	if op != "enterActivity" && op != "getReward" && !e.activityOpen() {
		return nil, Deny("kyoto closed")
	}
	s, err := e.kyotoState(r)
	if err != nil {
		return nil, err
	}
	if op != "enterActivity" && area != 1 {
		return nil, Deny("unknown kyoto area")
	}
	out := map[string]any{}
	switch op {
	case "enterActivity":
		return e.KyotoView(r)
	case "chooseReward":
		if !s.Area.CanChoose || len(reward) > 100 {
			return nil, Deny("kyoto reward locked")
		}
		parts := strings.Split(reward, "#")
		if len(parts) != 3 {
			return nil, Deny("choose all kyoto rewards")
		}
		chosen := map[int64]int64{}
		for _, part := range parts {
			kv := strings.Split(part, "=")
			if len(kv) != 2 {
				return nil, Deny("invalid kyoto reward")
			}
			id, er := strconv.ParseInt(kv[0], 10, 64)
			if er != nil {
				return nil, Deny("invalid monster")
			}
			n, er := strconv.ParseInt(kv[1], 10, 64)
			if er != nil || id < 101 || id > 103 || n < 1 || n > int64(len(activityRewardPools["kyoto.choice"])) || chosen[id] != 0 {
				return nil, Deny("invalid reward choice")
			}
			chosen[id] = n
		}
		s.Area.ChooseReward = []KyotoChoice{}
		for id := int64(101); id <= 103; id++ {
			s.Area.ChooseReward = append(s.Area.ChooseReward, KyotoChoice{ID: id, RewardID: chosen[id]})
		}
		s.Area.Reward = reward
	case "reset":
		if !s.Area.CanReset {
			return nil, Deny("defeat boss before reset")
		}
		s.Round++
		old := s.Area
		s.Area = kyotoFresh(s.Round)
		s.Area.BigKillCnt = old.BigKillCnt
		s.Area.Award = old.Award
	case "getReward":
		// Readback of actually granted rewards; shooting grants atomically. This
		// otherwise unused native wrapper must never grant the same prize twice.
		out["awardData"] = s.Earned
	case "shoot":
		if cnt < 1 || cnt > 10 || cnt > 1 && s.Kills < 10 {
			return nil, Deny("kyoto batch locked")
		}
		if len(s.Area.ChooseReward) != 3 {
			return nil, Deny("choose kyoto rewards first")
		}
		hp := int64(0)
		for _, m := range s.Area.FightMonster {
			if m.HP <= 0 || m.HP > 3 {
				return nil, Deny("invalid monster hp")
			}
			hp += m.HP
		}
		cnt = min(cnt, hp)
		if cnt <= 0 || s.Shots+cnt > 100000 {
			return nil, Deny("no available kyoto shots")
		}
		if err = Spend(r, 101000, cnt); err != nil {
			return nil, err
		}
		s.Area.CanChoose = false
		aw := NewAward()
		dead := []KyotoMonster{}
		actions := []int64{}
		for i := int64(0); i < cnt; i++ {
			index := int(s.Shots % int64(len(s.Area.FightMonster)))
			m := &s.Area.FightMonster[index]
			actions = append(actions, m.Pos)
			m.HP--
			s.Shots++
			day := (e.Sec() + 28800) / 86400
			if s.DailyDay != day {
				s.DailyDay, s.DailyShots = day, 0
			}
			s.DailyShots++
			s.Score += 100
			shot, _ := activityPoolPrize("kyoto.shot", 0)
			if err = e.Grant(r, aw, shot.Item, shot.Count); err != nil {
				return nil, err
			}
			if m.HP == 0 {
				dead = append(dead, *m)
				s.Kills++
				for j := range s.Area.ChooseMonster {
					if s.Area.ChooseMonster[j].ID == m.ID {
						s.Area.ChooseMonster[j].FightCnt++
					}
				}
				for _, choice := range s.Area.ChooseReward {
					if choice.ID == m.ID {
						prize, er := activityPoolPrize("kyoto.choice", choice.RewardID-1)
						if er != nil {
							return nil, er
						}
						if err = e.Grant(r, aw, prize.Item, prize.Count); err != nil {
							return nil, err
						}
						found := false
						for j := range s.Area.Award {
							a := &s.Area.Award[j]
							if a.ID == m.ID && a.RewardID == choice.RewardID {
								a.ChooseCnt++
								found = true
							}
						}
						if !found {
							s.Area.Award = append(s.Area.Award, KyotoChosen{ID: m.ID, RewardID: choice.RewardID, ChooseCnt: 1})
						}
					}
				}
				if m.ID == 103 {
					s.Area.CanReset = true
					s.Area.BigKillCnt++
				}
				s.Area.FightMonster = append(s.Area.FightMonster[:index], s.Area.FightMonster[index+1:]...)
			}
		}
		s.Earned.IDs = append(s.Earned.IDs, aw.IDs...)
		s.Earned.Counts = append(s.Earned.Counts, aw.Counts...)
		out["awardData"], out["dead"], out["actionId"] = aw, dead, actions
	default:
		return nil, Deny(fmt.Sprintf("unknown kyoto operation %s", op))
	}
	out["areaData"] = s.Area
	if err = e.saveKyoto(r, s); err != nil {
		return nil, err
	}
	return out, nil
}
