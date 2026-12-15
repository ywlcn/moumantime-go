package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

//go:embed catalogs/civilization_funds.json
var civilizationFundJSON []byte

type civilizationFundRule struct {
	ID, Child, Attribute            int64
	Pre                             []int64
	Metric, Label, Banner, Entrance string
	Definition                      *ActivityDefinition
}

var civilizationFunds = func() []civilizationFundRule {
	var c struct {
		Version int
		Funds   []civilizationFundRule
	}
	if err := json.Unmarshal(civilizationFundJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Funds) != 54 {
		panic("incomplete native civilization fund catalog")
	}
	seen := map[int64]bool{}
	children := map[int64]bool{}
	for _, r := range c.Funds {
		if r.ID <= 0 || r.ID >= 900 || seen[r.ID] || children[r.Child] || r.Label == "" {
			panic("invalid civilization fund identity")
		}
		seen[r.ID] = true
		children[r.Child] = true
		if r.ID != 801 && (r.Definition == nil || r.Definition.ID != r.ID || r.Definition.Child != r.Child || r.Definition.Type != 105 || len(r.Definition.Conditions) == 0) {
			panic("invalid civilization fund definition")
		}
	}
	for _, r := range c.Funds {
		for _, pre := range r.Pre {
			if !seen[pre] || pre == r.ID {
				panic("invalid civilization fund predecessor")
			}
		}
	}
	return c.Funds
}()

func civilizationFund(id int64) *civilizationFundRule {
	for i := range civilizationFunds {
		if civilizationFunds[i].ID == id {
			return &civilizationFunds[i]
		}
	}
	return nil
}
func civilizationFundDefinitions() []ActivityDefinition {
	out := []ActivityDefinition{}
	for _, r := range civilizationFunds {
		if r.Definition != nil {
			out = append(out, *r.Definition)
		}
	}
	return out
}
func civilizationFundValue(r *storage.Role, id int64) int64 {
	rule := civilizationFund(id)
	if rule == nil {
		return 0
	}
	switch rule.Metric {
	case "direct":
		return max(int64(0), Get(r, rule.Attribute))
	case "joy":
		v, err := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
		if err == nil && v != nil {
			return max(int64(0), v.StateID)
		}
	case "treasure":
		v, err := readPrivate[*treasureState](r, TreasureKey)
		if err == nil && v != nil {
			return int64(len(v.Items))
		}
	case "sum", "count":
		cacheKey := "fund:" + rule.Metric + ":" + strconv.FormatInt(rule.Attribute, 10)
		if r.Scratch != nil {
			if total, ok := r.Scratch[cacheKey].(int64); ok {
				return total
			}
		}
		total := int64(0)
		for raw := range r.Attributes {
			key, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || key < 100000 || key%100000 != rule.Attribute {
				continue
			}
			n := Get(r, key)
			if n > 0 {
				if rule.Metric == "count" {
					n = 1
				}
				if n > 9007199254740991-total {
					return 9007199254740991
				}
				total += n
			}
		}
		if r.Scratch == nil {
			r.Scratch = map[string]any{}
		}
		r.Scratch[cacheKey] = total
		return total
	}
	return 0
}
func (e *Engine) civilizationFundPredecessors(r *storage.Role, id int64) error {
	rule := civilizationFund(id)
	if rule == nil {
		return nil
	}
	for _, previous := range rule.Pre {
		d := activityDefinitionByID(previous)
		p, err := e.activityProgress(r, previous)
		if err != nil {
			return err
		}
		for _, c := range d.Conditions {
			if !p.Claim[objectiveKey(c.ID, 0)] || !p.Claim[objectiveKey(c.ID, 1)] {
				return Deny("previous civilization fund rewards incomplete")
			}
		}
	}
	return nil
}
func civilizationFundTitle(d ActivityDefinition) (string, string) {
	if r := civilizationFund(d.ID); r != nil {
		return fmt.Sprintf("%s达到 {0}", r.Label), fmt.Sprintf("%s达到 {0}", r.Label)
	}
	return "活动目标", "达到 {0}"
}
