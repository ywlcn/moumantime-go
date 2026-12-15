package gameplay

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalogs/yan_fire_tasks.json
var yanFireTaskJSON []byte
var yanFireTasks = func() []ActivityObjective {
	var c struct {
		Version    int
		Conditions []ActivityObjective
	}
	if err := json.Unmarshal(yanFireTaskJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Conditions) != 11 {
		panic("invalid yan fire task catalog")
	}
	for _, v := range c.Conditions {
		if v.Type != 331 || v.ID < 100 || v.SourceID != 1 || v.Client || v.Target < 2 {
			panic("invalid yan fire task source")
		}
	}
	return c.Conditions
}()

// Keep the original ID 1 and its rewards/receipts; appended tiers read the same
// battle-owned kill count and do not enable client-triggered progress.
func YanFireTaskDefinition(d ActivityDefinition) ActivityDefinition {
	if d.ID != 813 {
		return d
	}
	d.Conditions = append(append([]ActivityObjective(nil), d.Conditions...), yanFireTasks...)
	return d
}
