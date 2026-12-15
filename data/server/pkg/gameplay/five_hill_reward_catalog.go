package gameplay

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

//go:embed catalogs/five_hill_rewards.json
var fiveHillRewardsJSON []byte

//go:embed catalogs/treasure_hunting_rewards.json
var huntingRewardsJSON []byte

//go:embed catalogs/kyoto_rewards.json
var kyotoRewardsJSON []byte

//go:embed catalogs/lion_treasure_rewards.json
var lionRewardsJSON []byte

type adventureObjective struct {
	ActivityObjective
	Label string
	Kind  int64
	Daily bool
}
type adventureOffer struct {
	ActivityOffer
	Label    string
	ShopType int64
	Param    string
}
type adventureRewards struct {
	Version    int
	Activity   int64
	Conditions []adventureObjective
	Mall       []adventureOffer
}

var adventureRewardCatalogs = loadAdventureRewards()

func loadAdventureRewards() map[int64]adventureRewards {
	out := map[int64]adventureRewards{}
	for _, raw := range [][]byte{fiveHillRewardsJSON, huntingRewardsJSON, kyotoRewardsJSON, lionRewardsJSON} {
		var c adventureRewards
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			panic(err)
		}
		if c.Version != 1 || (c.Activity != 863 && c.Activity != 848 && c.Activity != 845 && c.Activity != 844) {
			panic("invalid adventure reward catalog")
		}
		seen := map[int64]bool{}
		for _, v := range c.Conditions {
			if v.ID < 700 || seen[v.ID] || v.Target <= 0 || !v.Client || v.Type == 888 || len(v.Normal) == 0 {
				panic("invalid adventure objective")
			}
			seen[v.ID] = true
		}
		seen = map[int64]bool{}
		for _, v := range c.Mall {
			if seen[v.ID] || v.Cost <= 0 || v.CostItem <= 0 || v.Limit <= 0 || len(v.Rewards) == 0 {
				panic("invalid adventure offer")
			}
			seen[v.ID] = true
		}
		out[c.Activity] = c
	}
	return out
}
func adventureRewardDefinition(d ActivityDefinition) ActivityDefinition {
	c, ok := adventureRewardCatalogs[d.ID]
	if !ok {
		return d
	}
	d.Conditions = append([]ActivityObjective(nil), d.Conditions...)
	d.Mall = append([]ActivityOffer(nil), d.Mall...)
	for _, v := range c.Conditions {
		d.Conditions = append(d.Conditions, v.ActivityObjective)
	}
	for _, v := range c.Mall {
		d.Mall = append(d.Mall, v.ActivityOffer)
	}
	return d
}

// Client=true only selects the server progress map. Native types are not 888,
// so clienttrigger cannot write these authoritative journey/daily counters.
func (e *Engine) prepareAdventureRewardProgress(r *storage.Role, id int64, p *ActivityProgress) error {
	c, ok := adventureRewardCatalogs[id]
	if !ok {
		return nil
	}
	var score, rolls, union, daily int64
	if id == 863 {
		j, err := readPrivate[FiveHillJourney](r, fiveHillLocalKey)
		if err != nil {
			return err
		}
		if j.Begin == p.Period {
			score, rolls, union = j.Score, j.Rolls, Get(r, 20154)
		}
	} else {
		day := (e.Sec() + 28800) / 86400
		if id == 848 {
			s, err := e.huntingState(r)
			if err != nil {
				return err
			}
			if s.DailyDay == day {
				daily = s.DailyFires
			}
		} else if id == 845 {
			s, err := e.kyotoState(r)
			if err != nil {
				return err
			}
			if s.DailyDay == day {
				daily = s.DailyShots
			}
		} else {
			s, err := e.lionState(r)
			if err != nil {
				return err
			}
			daily = s.Daily
		}
		if p.Receipts["adventure:daily"] != day {
			for _, v := range c.Conditions {
				if v.Daily {
					for tier := int64(0); tier <= 2; tier++ {
						delete(p.Claim, objectiveKey(v.ID, tier))
					}
				}
			}
			p.Receipts["adventure:daily"] = day
		}
	}
	for _, v := range c.Conditions {
		n := daily
		if id == 863 {
			switch v.Type {
			case 154:
				n = score
			case 155:
				n = union
			case 156:
				n = rolls
			}
		}
		p.Progress[v.ID] = n
	}
	return nil
}
func decorateAdventureRewards(d ActivityDefinition, detail map[string]any) {
	c, ok := adventureRewardCatalogs[d.ID]
	if !ok {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	conditions := map[int64]adventureObjective{}
	for _, v := range c.Conditions {
		conditions[v.ID] = v
	}
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		v, found := conditions[row["conditionId"].(int64)]
		if !found {
			continue
		}
		row["title"], row["desc"] = v.Label, v.Label
		if v.Type == 156 {
			row["param"] = []string{strconv.FormatInt(v.Kind, 10), strconv.FormatInt(v.Target, 10)}
		}
		if v.Type == 155 {
			var power int64
			for _, slot := range v.Normal {
				for _, prize := range slot {
					if prize.Item == 137015 {
						power += prize.Count
					}
				}
			}
			row["param"] = []string{strconv.FormatInt(v.Target, 10), strconv.FormatInt(power, 10)}
		}
		if v.Type == 154 {
			row["extendParam"] = fmt.Sprintf("0|%d", v.ID-700)
		}
		if v.Daily {
			row["refresh"] = 1
		}
		if d.ID == 844 {
			row["extendParam"] = "1"
		}
	}
	offers := map[int64]adventureOffer{}
	for _, v := range c.Mall {
		offers[v.ID] = v
	}
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		v, found := offers[row["id"].(int64)]
		if !found {
			continue
		}
		row["name"], row["shopType"], row["param"] = v.Label, v.ShopType, v.Param
	}
}
