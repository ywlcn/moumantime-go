package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"strconv"
)

// Type-72 treasures belong to the current activity, not permanent item inventory.
// The client consumes Award IDs for the acquisition popup and buffInfoList for
// ownership. Both are emitted from this persisted activity ledger.
func (e *Engine) chaosAwardTreasure(s *ChaosJourneyExploreState, a *Award) (int64, error) {
	if len(explorationCatalog.Buffs) == 0 || s.Serial < 1 {
		return 0, Deny("chaos treasure catalog unavailable")
	}
	if s.Buffs == nil {
		s.Buffs = map[int64]int64{}
	}
	for i := 0; i < len(explorationCatalog.Buffs); i++ {
		row := explorationCatalog.Buffs[(s.Serial-1+int64(i))%int64(len(explorationCatalog.Buffs))]
		id := row.N("itemId")
		n := s.Buffs[id]
		if n < 0 || n > explorationCatalog.BuffMaxCount {
			return 0, fmt.Errorf("invalid persisted chaos treasure count")
		}
		if n == explorationCatalog.BuffMaxCount {
			continue
		}
		item := e.Config.Get("Item", id)
		if item == nil || item.N("type") != 72 || e.Config.Get("ChaosJourneyZhaoBao", id) == nil {
			return 0, Deny("invalid chaos treasure resource")
		}
		s.Buffs[id] = n + 1
		a.IDs = append(a.IDs, Key(13005, id))
		a.Counts = append(a.Counts, 1)
		return id, nil
	}
	return 0, nil
}
func chaosTreasureInfo(s *ChaosJourneyExploreState) []any {
	out := []any{}
	for _, row := range explorationCatalog.Buffs {
		id := row.N("itemId")
		if n := s.Buffs[id]; n > 0 {
			out = append(out, map[string]any{"buffId": id, "num": n})
		}
	}
	return out
}
func (e *Engine) chaosTreasurePower(r *storage.Role, base int64) (int64, error) {
	if base < 0 {
		return 0, fmt.Errorf("invalid chaos base power")
	}
	s, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
	if err != nil {
		return 0, err
	}
	period, _, _ := e.activityPeriod()
	if s == nil || s.Period != period {
		return base, nil
	}
	rate := int64(1000)
	fund, err := e.chaosFundState(r, 818)
	if err != nil {
		return 0, err
	}
	if fund.Tiers[2] {
		bonus, er := strconv.ParseInt(explorationParameters("Chaos")["CHAOS_JOURNEY_BATTLE_PASS_POWER_RATE"], 10, 64)
		if er != nil || bonus < 0 || bonus > 100000 {
			return 0, fmt.Errorf("invalid chaos fund power bonus")
		}
		rate += bonus
	}
	for _, row := range explorationCatalog.Buffs {
		n := s.Buffs[row.N("itemId")]
		add := row.N("rate")
		if n < 0 || n > explorationCatalog.BuffMaxCount || add < 0 || add > 100000 {
			return 0, fmt.Errorf("invalid chaos treasure power config/state")
		}
		rate += n * add
	}
	if rate <= 0 || base > math.MaxInt64/rate {
		return 0, fmt.Errorf("chaos treasure power overflow")
	}
	return base * rate / 1000, nil
}
