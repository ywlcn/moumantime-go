package gameplay

import (
	"shiguang/pkg/storage"
)

type WarWorldClock struct {
	World  string
	Opened int64
}

// One durable epoch per world. Role 3061 remains untouched; only war uses this anchor.
func (e *Engine) WarWorldClockSync(shared *storage.Role, roles map[string]*storage.Role) error {
	clock, err := readPrivate[WarWorldClock](shared, "war:world-clock")
	if err != nil {
		return err
	}
	if clock.Opened == 0 {
		opened := e.Sec()
		for _, r := range roles {
			if r.Account == shared.Account {
				continue
			}
			v := Get(r, 3061)
			if v > 0 && v < opened {
				opened = v
			}
		}
		territory, er := readWarTerritory(shared)
		if er != nil {
			return er
		}
		highest := int64(0)
		for _, c := range territory.Cities {
			highest = max(highest, c.Round)
		}
		for round := range territory.Archive {
			highest = max(highest, round)
		}
		current := int64(1) + (e.Sec()-opened)/(7*86400)
		if highest > current {
			if highest > 100000 {
				return Deny("invalid historical war round")
			}
			opened -= (highest - current) * 7 * 86400
		}
		if opened <= 0 {
			return Deny("invalid world opening anchor")
		}
		clock = WarWorldClock{World: shared.Account, Opened: opened}
		if err = writePrivate(shared, "war:world-clock", clock); err != nil {
			return err
		}
	}
	if clock.World != shared.Account || clock.Opened <= 0 || clock.Opened > e.Sec() {
		return Deny("invalid durable world clock")
	}
	for _, r := range roles {
		if r.Account == shared.Account {
			continue
		}
		if err = writePrivate(r, "war:world-clock", clock); err != nil {
			return err
		}
	}
	return nil
}
