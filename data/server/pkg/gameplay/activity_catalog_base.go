package gameplay

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
)

// All generic activity base rules are maintained in one versioned catalog.
// The embedded document is immutable after building; per-request copies keep
// decorators and account-specific offers from leaking into other accounts.
//
//go:embed catalogs/activities.json
var activityBaseJSON []byte

type activityBaseCatalog struct {
	Version    int
	Activities []ActivityDefinition
}

var activityBase = mustLoadActivityBase()

func mustLoadActivityBase() []ActivityDefinition {
	var catalog activityBaseCatalog
	decoder := json.NewDecoder(bytes.NewReader(activityBaseJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&catalog); err != nil {
		panic(fmt.Errorf("activity base catalog: %w", err))
	}
	if catalog.Version != 1 || len(catalog.Activities) == 0 {
		panic("invalid activity base catalog version")
	}
	seen := map[int64]bool{}
	for _, d := range catalog.Activities {
		if d.ID <= 0 || d.ID >= 900 || seen[d.ID] || d.Type <= 0 || d.Unlock <= 0 || d.Name == "" {
			panic(fmt.Sprintf("invalid activity identity %d", d.ID))
		}
		seen[d.ID] = true
		offers := map[int64]bool{}
		for _, o := range d.Mall {
			if o.ID <= 0 || offers[o.ID] || o.Cost < 0 || o.Limit <= 0 || (o.Cost > 0 && o.CostItem <= 0) {
				panic(fmt.Sprintf("invalid activity offer %d/%d", d.ID, o.ID))
			}
			offers[o.ID] = true
		}
	}
	return catalog.Activities
}

func cloneActivitySlots(src ActivitySlots) ActivitySlots {
	if src == nil {
		return nil
	}
	dst := make(ActivitySlots, len(src))
	for i := range src {
		dst[i] = append([]ActivityPrize(nil), src[i]...)
	}
	return dst
}

var (
	activityCatalogOnce sync.Once
	activityCatalogData []ActivityDefinition
)

// The prepared catalog is read-only. Callers that append offers or conditions
// must use genericActivityDefinitions, which returns an isolated copy.
func activityCatalog() []ActivityDefinition {
	activityCatalogOnce.Do(func() {
		activityCatalogData = genericActivityDefinitions()
	})
	return activityCatalogData
}

func genericActivityDefinitions() []ActivityDefinition {
	out := append([]ActivityDefinition(nil), activityBase...)
	out = append(out, civilizationFundDefinitions()...)
	out = append(out, promotionalActivityDefinitions()...)
	for i := range out {
		out[i] = seaTreasureTaskDefinition(out[i])
		out[i] = adventureRewardDefinition(out[i])
		out[i] = applyJourneyTaskDefinition(out[i])
		out[i] = YanFireTaskDefinition(out[i])
		if out[i].ID == SeasonQueryActivityID {
			out[i] = seasonCatalogDefinition(out[i])
		}
		out[i] = voyageScoreTaskDefinition(out[i])
		out[i] = applyActivityTaskThemeRewards(out[i])
		d := &out[i]
		d.Replacements = append([]int64(nil), d.Replacements...)
		d.Conditions = append([]ActivityObjective(nil), d.Conditions...)
		for j := range d.Conditions {
			c := &d.Conditions[j]
			c.Normal = cloneActivitySlots(c.Normal)
			c.Paid = append([]ActivitySlots(nil), c.Paid...)
			for k := range c.Paid {
				c.Paid[k] = cloneActivitySlots(c.Paid[k])
			}
		}
		d.Mall = append([]ActivityOffer(nil), d.Mall...)
		for j := range d.Mall {
			d.Mall[j].Rewards = cloneActivitySlots(d.Mall[j].Rewards)
		}
	}
	return out
}

func activityDefinitionByID(id int64) ActivityDefinition {
	for _, d := range genericActivityDefinitions() {
		if d.ID == id {
			return d
		}
	}
	panic(fmt.Sprintf("missing activity catalog identity %d", id))
}

// The native client caches common/unique configuration by this opaque token.
// Hash only static configuration, never purchases or player progress.
func stampActivityConfig(detail map[string]any) error {
	config, ok := detail["detailConfig"].(map[string]any)
	if !ok {
		return fmt.Errorf("missing activity detail configuration")
	}
	raw, err := json.Marshal([]any{config["commonConfig"], config["uniqueConfig"]})
	if err != nil {
		return err
	}
	digest := sha256.Sum256(raw)
	config["md5"] = hex.EncodeToString(digest[:])
	return nil
}

// Hash the complete static payload so reward edits invalidate native caches,
// including specialized activities whose old tokens only named a catalog version.
func stampedActivityDetail(value any, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	detail, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid activity detail payload")
	}
	if err := stampActivityConfig(detail); err != nil {
		return nil, err
	}
	return detail, nil
}
