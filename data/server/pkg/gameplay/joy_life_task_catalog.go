package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

// Read committed practice state only. Opening the task screen never enters the
// game, advances training, creates missions, or invents a completed event.
func (e *Engine) expandedPracticeTaskValue(r *storage.Role, source string, period int64) (int64, error) {
	p, err := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
	if err != nil {
		return 0, err
	}
	if p == nil || p.Period != period {
		return 0, nil
	}
	if e.joyLifeStateRow(p.StateID) == nil {
		return 0, Deny("invalid practice task state")
	}
	switch source {
	case "realm":
		return p.StateID, nil
	case "power":
		_, v := e.joyLifeProperty(p)
		if p.Forge != nil {
			v = max(v, p.Forge.MaxPower)
		}
		return v, nil
	case "grids":
		if p.PVE == nil {
			return 0, nil
		}
		n := int64(0)
		for _, m := range p.PVE.Missions {
			if m == nil {
				continue
			}
			seen := map[string]bool{}
			for _, g := range m.Grids {
				if g != nil && g.FinishStatus == 2 {
					k := fmt.Sprintf("%d:%d", g.X, g.Y)
					if !seen[k] {
						seen[k] = true
						n++
					}
				}
			}
		}
		return n, nil
	}
	return 0, Deny("unknown practice task source")
}
