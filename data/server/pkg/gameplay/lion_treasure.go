package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type lionTreasureState struct {
	Period, Day, Count, Daily, Luck, Choice, Last int64
	First, Batch, Auto                            bool
	Rare                                          map[int64]int64
}
type LionTreasureNotice struct {
	DrawTime int64  `json:"drawTime" msgpack:"drawTime"`
	RoleID   int64  `json:"roleId" msgpack:"roleId"`
	Award    string `json:"award" msgpack:"award"`
}
type lionTreasurePublic struct {
	Period   int64
	Notices  []LionTreasureNotice
	Accounts map[string]bool
}

func (e *Engine) lionState(r *storage.Role) (lionTreasureState, error) {
	s, err := readPrivate[lionTreasureState](r, "lion-treasure:v1")
	if err != nil {
		return s, err
	}
	p, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	if s.Period != p {
		s = lionTreasureState{Period: p, Choice: -1, Last: -1, Rare: map[int64]int64{}}
	}
	if s.Day != day {
		s.Day = day
		s.Daily = 0
	}
	if s.Rare == nil {
		s.Rare = map[int64]int64{}
	}
	if s.Choice < -1 || s.Choice >= int64(len(activityRewardPools["lion.rare"])) || s.Count < 0 || s.Luck < 0 || s.Luck > 9 {
		return s, Deny("invalid lion state")
	}
	return s, nil
}
func (e *Engine) saveLion(r *storage.Role, s lionTreasureState) error {
	if err := writePrivate(r, "lion-treasure:v1", s); err != nil {
		return err
	}
	for k, v := range map[int64]any{1106: s.Count, 2106: s.Daily, 3106: s.Luck, 4106: s.Choice, 6106: s.Batch, 8106: s.Count, 9106: s.First, 17106: s.Last, 18106: s.Auto} {
		r.Set(Key(k, 844), v)
	}
	for i := int64(0); i < int64(len(activityRewardPools["lion.rare"])); i++ {
		r.Set(Key(5106, 844000+i), s.Rare[i])
	}
	p, err := e.activityProgress(r, 844)
	if err != nil {
		return err
	}
	p.Progress[1] = s.Count
	return saveActivityProgress(r, 844, p)
}
func (e *Engine) LionTreasureProject(r *storage.Role) error {
	if Get(r, Key(2004, 3005)) == 0 {
		return nil
	}
	s, err := e.lionState(r)
	if err != nil {
		return err
	}
	return e.saveLion(r, s)
}
func lionPrizes() [][2]int64 {
	prizes := [][2]int64{}
	for _, row := range activityRewardPools["lion.common"] {
		p := row.Rewards[0]
		prizes = append(prizes, [2]int64{p.Item, p.Count})
	}
	return prizes
}
func (e *Engine) LionTreasure(shared, r *storage.Role, op string, n int64, flag bool) (any, error) {
	if _, err := e.genericDefinition(r, 844); err != nil {
		return nil, err
	}
	if op != "view" && !e.activityOpen() {
		return nil, Deny("lion treasure closed")
	}
	s, err := e.lionState(r)
	if err != nil {
		return nil, err
	}
	pub, err := readPrivate[lionTreasurePublic](shared, "lion-treasure:public:v1")
	if err != nil {
		return nil, err
	}
	if pub.Period != s.Period {
		pub = lionTreasurePublic{Period: s.Period, Notices: []LionTreasureNotice{}}
	}
	if pub.Notices == nil {
		pub.Notices = []LionTreasureNotice{}
	}
	aw := NewAward()
	ids := []int64{}
	switch op {
	case "view":
		return map[string]any{"msg": pub.Notices}, nil
	case "firstEnter":
		if !s.First {
			if err = e.Grant(r, aw, 101000, 3); err != nil {
				return nil, err
			}
			s.First = true
		}
	case "setBatchDraw":
		if flag && s.Count < 10 {
			return nil, Deny("lion batch needs ten actual draws")
		}
		s.Batch = flag
	case "selectRareAward":
		if !s.First || n < 0 || n >= int64(len(activityRewardPools["lion.rare"])) || s.Rare[n] >= 100 {
			return nil, Deny("invalid or exhausted rare choice")
		}
		s.Choice = n
		s.Last = n
	case "draw":
		if !s.First || s.Choice < 0 || s.Rare[s.Choice] >= 100 || n != 1 && n != 10 || n == 10 && s.Count < 10 || s.Count+n > 100000 {
			return nil, Deny("invalid lion draw")
		}
		if err = Spend(r, 101000, n); err != nil {
			return nil, err
		}
		choice := s.Choice
		rare := false
		for i := int64(0); i < n; i++ {
			s.Count++
			s.Daily++
			s.Luck++
			if err = e.Grant(r, aw, 100000, 1); err != nil {
				return nil, err
			}
			if s.Luck == 10 {
				if s.Rare[choice] >= 100 {
					return nil, Deny("rare pool exhausted")
				}
				s.Luck = 0
				s.Rare[choice]++
				rare = true
				ids = append(ids, 9)
				prize, er := activityPoolPrize("lion.rare", choice)
				if er != nil {
					return nil, er
				}
				if err = e.Grant(r, aw, prize.Item, prize.Count); err != nil {
					return nil, err
				}
				pub.Notices = append(pub.Notices, LionTreasureNotice{DrawTime: e.Sec(), RoleID: r.ID, Award: fmt.Sprintf("%d=%d", prize.Item, prize.Count)})
				if len(pub.Notices) > 100 {
					pub.Notices = pub.Notices[len(pub.Notices)-100:]
				}
			} else {
				roll, er := activityPoolRoll("lion.common")
				if er != nil {
					return nil, er
				}
				prize := lionPrizes()[roll]
				ids = append(ids, roll+1)
				if err = e.Grant(r, aw, prize[0], prize[1]); err != nil {
					return nil, err
				}
			}
		}
		if rare {
			s.Choice = -1
		}
	default:
		return nil, Deny("unknown lion treasure operation")
	}
	if pub.Accounts == nil {
		pub.Accounts = map[string]bool{}
	}
	pub.Accounts[r.Account] = true
	if err = e.saveLion(r, s); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "lion-treasure:public:v1", pub); err != nil {
		return nil, err
	}
	return map[string]any{"award": aw, "ids": ids}, nil
}
func LionTreasureLastNotice(shared *storage.Role) ([]string, *LionTreasureNotice, error) {
	pub, err := readPrivate[lionTreasurePublic](shared, "lion-treasure:public:v1")
	if err != nil {
		return nil, nil, err
	}
	if len(pub.Notices) == 0 {
		return nil, nil, nil
	}
	accounts := []string{}
	for a := range pub.Accounts {
		accounts = append(accounts, a)
	}
	return accounts, &pub.Notices[len(pub.Notices)-1], nil
}
func (e *Engine) LionTreasureUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 844); err != nil {
		return err
	}
	if value < 0 || value > 1 {
		return Deny("invalid lion preference")
	}
	if id == 10106 || id == 15106 {
		r.Set(id, value)
		return nil
	}
	if id != Key(18106, 844) {
		return Deny("invalid lion preference scope")
	}
	s, err := e.lionState(r)
	if err != nil {
		return err
	}
	if value == 1 && s.Last < 0 {
		return Deny("select a real rare reward before auto selection")
	}
	s.Auto = value == 1
	return e.saveLion(r, s)
}
