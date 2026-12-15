package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) chaosPVEBasePower(r *storage.Role) (int64, error) {
	team, err := e.FormationBattleTeam(r, 1)
	if err != nil {
		return 0, err
	}
	power := int64(0)
	for _, g := range team.Giants {
		if g.Power < 0 || power > math.MaxInt64/3-g.Power {
			return 0, fmt.Errorf("chaos PVE power overflow")
		}
		power += g.Power
	}
	if power <= 0 {
		return 0, Deny("chaos PVE formation required")
	}
	return power, nil
}
func (e *Engine) chaosPVEPower(r *storage.Role) (int64, error) {
	power, err := e.chaosPVEBasePower(r)
	if err != nil {
		return 0, err
	}
	power, err = e.chaosTreasurePower(r, power)
	if err != nil {
		return 0, err
	}
	if power > math.MaxInt64/3 {
		return 0, fmt.Errorf("chaos PVE buff power overflow")
	}
	return power, nil
}
func (e *Engine) chaosPVECreate(r *storage.Role, s *ChaosJourneyExploreState) error {
	// NPC health is based on the original formation. Treasure boosts attacks,
	// never the opponent: otherwise gaining a treasure also weakens helpers.
	power, err := e.chaosPVEBasePower(r)
	if err != nil {
		return err
	}
	s.Event.ID = 100 + s.Region
	s.Event.MaxHP = fmt.Sprint(power * 3)
	s.Event.CurHP = s.Event.MaxHP
	s.Event.MaxExtraAttackCount = 2
	return nil
}
func (e *Engine) chaosPVEAttack(r *storage.Role, s *ChaosJourneyExploreState, award *Award) (map[string]any, error) {
	event := s.Event
	if event == nil || event.ID != 100+s.Region || event.MaxExtraAttackCount != 2 || event.AttackCount < 0 {
		return nil, fmt.Errorf("invalid chaos PVE event")
	}
	if event.AttackCount >= 3 || event.NextAttackTime > e.Sec()*1000 {
		return nil, Deny("chaos PVE attack unavailable")
	}
	hp, err := strconv.ParseInt(event.CurHP, 10, 64)
	if err != nil {
		return nil, err
	}
	maxHP, err := strconv.ParseInt(event.MaxHP, 10, 64)
	if err != nil || hp <= 0 || maxHP < hp {
		return nil, fmt.Errorf("invalid chaos PVE HP")
	}
	power, err := e.chaosPVEPower(r)
	if err != nil {
		return nil, err
	}
	hit := min(power, hp)
	hp -= hit
	event.CurHP = fmt.Sprint(hp)
	event.AttackCount++
	event.NextAttackTime = e.Sec()*1000 + 1000
	if hp == 0 {
		if s.Score == math.MaxInt64 {
			return nil, fmt.Errorf("chaos PVE score overflow")
		}
		if err = e.Grant(r, award, 101000, 1); err != nil {
			return nil, err
		}
		s.Score++
		s.Logs = append(s.Logs, ChaosJourneyExploreLog{Created: e.Sec() * 1000, Event: event.ID, Type: 1, Award: "101000=1", BuffID: 101000, BuffNum: 1})
		if len(s.Logs) > 100 {
			s.Logs = s.Logs[len(s.Logs)-100:]
		}
		s.Event = nil
	}
	return map[string]any{"eventType": int64(1), "win": hp == 0, "damage": fmt.Sprint(hit), "targetCurHp": fmt.Sprint(hp), "targetMaxHp": fmt.Sprint(maxHP), "awardData": award}, nil
}
