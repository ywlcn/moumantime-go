package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

// These are local operating rules. Native table identities and score grouping
// are retained; no claim, inventory or opponent score is invented.
//
//go:embed catalogs/season.json
var seasonCatalogJSON []byte

type seasonSource struct {
	ID, Group, ScoreType, Attribute, PointsPerUnit, Cap int64
	Kind, Title                                         string
	Targets                                             []int64
}
type seasonRewardRule struct {
	ID, Type, Target, Source, Group, Max int64
	Title                                string
	Rewards                              ActivitySlots
	Paid                                 []ActivitySlots
}
type seasonRules struct {
	Version int
	Sources []seasonSource
	Rewards []seasonRewardRule
	Mall    []ActivityOffer
}

var seasonCatalog = func() seasonRules {
	var c seasonRules
	if err := json.Unmarshal(seasonCatalogJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Sources) == 0 || len(c.Rewards) == 0 {
		panic("invalid season catalog")
	}
	seen := map[int64]bool{}
	for _, s := range c.Sources {
		if s.PointsPerUnit <= 0 || s.Cap <= 0 || s.Cap > 1000000 {
			panic("invalid season score scale")
		}
	}
	for _, v := range c.Rewards {
		if v.ID <= 0 || seen[v.ID] || v.Target <= 0 {
			panic("invalid season objective")
		}
		seen[v.ID] = true
	}
	return c
}()

func seasonCatalogDefinition(base ActivityDefinition) ActivityDefinition {
	base.Funds = true
	base.Rank = 2691
	for _, v := range seasonCatalog.Rewards {
		base.Conditions = append(base.Conditions, ActivityObjective{ID: v.ID, Type: v.Type, Target: v.Target, Client: true, Normal: v.Rewards, Paid: v.Paid})
	}
	base.Mall = seasonCatalog.Mall
	return base
}

func (e *Engine) seasonSourceValue(r *storage.Role, s seasonSource) int64 {
	switch s.Kind {
	case "trade":
		return e.tradeLevel(r)
	case "school":
		var total int64
		for _, v := range e.Config.Tables["School"] {
			total += max(int64(0), Get(r, Key(2112, v.N("tid"))))
		}
		return total
	default:
		return max(int64(0), Get(r, s.Attribute))
	}
}

func (e *Engine) prepareSeasonProgress(r *storage.Role, p *ActivityProgress) {
	// Once the activity closes, eligibility is the last persisted active score.
	// Growth in the settlement window cannot move an account to another tier.
	if !e.activityOpen() {
		return
	}
	season := Get(r, 1325)
	if season <= 0 || e.Config.Get("Season", season) == nil {
		season = 1
	}
	values := map[int64]int64{}
	module := map[int64]int64{}
	total := int64(0)
	for _, source := range seasonCatalog.Sources {
		value := e.seasonSourceValue(r, source)
		values[source.ID] = value
		score := min(source.Cap, min(value, (source.Cap+source.PointsPerUnit-1)/source.PointsPerUnit)*source.PointsPerUnit)
		for _, row := range e.Config.Tables["SeasonActivityScore"] {
			if row.N("season") != season || row.N("type") != source.ScoreType {
				continue
			}
			r.Set(Key(3325, row.N("tid")), score)
			r.Set(Key(4325, row.N("tid")), value)
		}
	}
	// Include every existing genuine score leaf, including future producers.
	for _, row := range e.Config.Tables["SeasonActivityScore"] {
		if row.N("season") != season {
			continue
		}
		score := max(int64(0), Get(r, Key(3325, row.N("tid"))))
		st := e.Config.Get("SeasonActivityScoreType", row.N("type"))
		typ := e.Config.Get("SeasonScoreType", st.N("type"))
		module[typ.N("belong_mod")] += score
		total += score
	}
	// The native 2691 board uses the same authoritative season score as the
	// score overview, frozen by the active-period guard above at settlement.
	p.Score = total
	points := int64(0)
	for _, v := range seasonCatalog.Rewards {
		if v.Source > 0 && p.Claim[objectiveKey(v.ID, 0)] {
			for _, slot := range v.Rewards {
				for _, a := range slot {
					if a.Item == 101000 {
						points += a.Count
					}
				}
			}
		}
	}
	for _, v := range seasonCatalog.Rewards {
		switch {
		case v.Source > 0:
			p.Progress[v.ID] = values[v.Source]
		case v.Type == 125:
			p.Progress[v.ID] = points
		case v.Type == 547:
			p.Progress[v.ID] = module[2]
		case v.Type == 548:
			p.Progress[v.ID] = module[1]
		default:
			p.Progress[v.ID] = total
		}
	}
}

func (e *Engine) validateSeasonClaims(d ActivityDefinition, p *ActivityProgress, ids []int64) error {
	if d.ID != SeasonQueryActivityID {
		return nil
	}
	_, end, settle := e.activityPeriod()
	for _, id := range ids {
		for _, v := range seasonCatalog.Rewards {
			if v.ID != id {
				continue
			}
			if v.Type == 547 || v.Type == 548 {
				score := p.Progress[id]
				if e.Sec() < end || e.Sec() >= settle || score <= 0 || score < v.Target || (v.Max > 0 && score > v.Max) {
					return Deny("season module reward not settled or outside tier")
				}
			}
		}
	}
	return nil
}

func decorateSeasonCatalog(detail map[string]any) {
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		id, _ := activityNumber(row["conditionId"])
		for _, v := range seasonCatalog.Rewards {
			if v.ID != id {
				continue
			}
			row["title"] = v.Title
			row["desc"] = v.Title + " {0}"
			row["extendParam2"] = fmt.Sprintf("%d|0", v.Group)
			switch v.Type {
			case 125:
				row["extendParam"] = "101000"
				row["extendParam2"] = "0|1"
			case 547, 548:
				row["extendParam"] = strconv.FormatInt(v.Max, 10)
			}
		}
	}
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		id, _ := activityNumber(row["id"])
		if id == 1 {
			row["name"] = "赛季进阶基金"
		} else {
			row["name"] = "赛季豪华基金"
		}
	}
}
