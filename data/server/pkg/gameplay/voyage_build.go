package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

const VoyageBuildActivityID int64 = 850

type voyageBuildState struct{ Built int64 }

func voyageBuildDefinition() ActivityDefinition {
	return activityDefinitionByID(VoyageBuildActivityID)
}

func voyageState(r *storage.Role) (voyageBuildState, error) {
	st, err := readPrivate[voyageBuildState](r, "voyage-build:v1")
	if err != nil {
		return st, err
	}
	if st.Built < 0 || st.Built > 4 {
		return st, Deny("invalid ship construction")
	}
	return st, nil
}

func (e *Engine) VoyageBuildProject(r *storage.Role) error {
	if Get(r, Key(2004, 5033)) == 0 {
		return nil
	}
	st, err := voyageState(r)
	if err != nil {
		return err
	}
	p, err := e.activityProgress(r, VoyageBuildActivityID)
	if err != nil {
		return err
	}
	p.Progress[1] = 1
	p.Progress[2] = st.Built
	return saveActivityProgress(r, VoyageBuildActivityID, p)
}

// The sea-country gate stays shut until the server marks map 2 open.
// A finished ship, or a week when 伟大启航 is not running, is that mark.
func (e *Engine) seaCountryReady(r *storage.Role) bool {
	st, err := voyageState(r)
	if err == nil && st.Built >= 4 {
		return true
	}
	if e != nil && e.RotateActivities && !e.rotationAllows(VoyageBuildActivityID) {
		return Get(r, Key(1012, 679)) > 0 || Get(r, Key(2004, 5033)) > 0 || (err == nil && st.Built > 0)
	}
	return false
}

func (e *Engine) reconcileSeaCountry(r *storage.Role) {
	if r == nil || Get(r, Key(14020, 2)) != 0 {
		return
	}
	if Get(r, Key(13061, 2)) == 0 && !e.seaCountryReady(r) {
		return
	}
	if Get(r, Key(13061, 2)) == 0 {
		r.Set(Key(13061, 2), 1)
	}
	_ = e.UnlockMapType(r, 2)
}

func voyageStagePrizes(stage int64) ActivitySlots {
	prizes := ActivitySlots{{{101000, stage}}}
	if stage < 4 {
		prizes = append(prizes, []ActivityPrize{{110195, 1}})
	}
	return prizes
}

// Local rules retain the original four build stages. Each committed stage
// consumes one actual hammer; stages 1..3 supply the next hammer.
// Personal progress is permanent; totalScore sums actual same-server builds.
func (e *Engine) VoyageBuild(r *storage.Role, op string, roles []*storage.Role) (any, error) {
	if _, err := e.genericDefinition(r, VoyageBuildActivityID); err != nil {
		return nil, err
	}
	st, err := voyageState(r)
	if err != nil {
		return nil, err
	}
	award := NewAward()
	if op == "usrHammer" {
		if !e.activityOpen() || st.Built >= 4 {
			return nil, Deny("ship construction closed or complete")
		}
		if err := Spend(r, 110195, 1); err != nil {
			return nil, err
		}
		st.Built++
		for _, slot := range voyageStagePrizes(st.Built) {
			for _, p := range slot {
				if err := e.Grant(r, award, p.Item, p.Count); err != nil {
					return nil, err
				}
			}
		}
		if err := writePrivate(r, "voyage-build:v1", st); err != nil {
			return nil, err
		}
		if st.Built >= 4 {
			e.reconcileSeaCountry(r)
		}
	} else if op != "enter" {
		return nil, Deny("unknown voyage operation")
	}
	if err := e.VoyageBuildProject(r); err != nil {
		return nil, err
	}
	total := st.Built
	seen := map[int64]bool{r.ID: true}
	for _, other := range roles {
		if other == nil || seen[other.ID] || Get(other, 1061) != Get(r, 1061) || Get(other, Key(2004, 5033)) == 0 {
			continue
		}
		seen[other.ID] = true
		state, err := voyageState(other)
		if err != nil {
			return nil, err
		}
		total += state.Built
	}
	p, err := e.activityProgress(r, VoyageBuildActivityID)
	if err != nil {
		return nil, err
	}
	p.Progress[52000] = total
	if err = saveActivityProgress(r, VoyageBuildActivityID, p); err != nil {
		return nil, err
	}
	return map[string]any{"totalScore": total, "personalScore": st.Built, "awardData": award}, nil
}

func decorateVoyageBuild(d ActivityDefinition, detail map[string]any) {
	if d.ID != VoyageBuildActivityID {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	params := []any{}
	for key, value := range map[string]string{"draw_id": "110195", "rate1": "1", "value1": "1", "unlockAward1": "1", "rate2": "1", "value2": "1", "unlockAward2": "1", "max_score": "4"} {
		params = append(params, map[string]any{"param": key, "value": value})
	}
	for n := int64(1); n <= 4; n++ {
		var rewards []string
		for _, slot := range voyageStagePrizes(n) {
			for _, p := range slot {
				rewards = append(rewards, fmt.Sprintf("%d=%d", p.Item, p.Count))
			}
		}
		params = append(params, map[string]any{"param": "use_hammer_" + strconv.FormatInt(n, 10), "value": strings.Join(rewards, "|")})
	}
	common["paramConfig"] = params
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		if cid := row["conditionId"].(int64); cid >= 52001 && cid < 52013 {
			row["type"] = int64(52)
			row["title"] = "同服造船里程碑"
			row["desc"] = "同服累计造船达到 {0}"
			row["extendParam2"] = "0|0|1"
			continue
		}
		row["extendParam2"] = "0|0|0"
		if row["conditionId"].(int64) == 2 {
			row["type"] = int64(131)
			row["title"] = "完成造船"
		} else {
			row["extendParam2"] = "0|0|1"
			row["title"] = "造船准备"
		}
	}
}
