package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const JigsawPuzzleActivityID int64 = 852

// The original QixiSignScale resource contains exactly 25 _tile components.
// Local economy: each unlocked calendar day's task grants five feathers;
// activating a distinct tile costs one feather, with five milestone rewards.
type jigsawPuzzleState struct {
	Period int64
	Tiles  [25]bool
}

func jigsawPuzzleDefinition() ActivityDefinition {
	return activityDefinitionByID(JigsawPuzzleActivityID)
}

func (e *Engine) jigsawPuzzleState(r *storage.Role) (*jigsawPuzzleState, error) {
	st, err := readPrivate[*jigsawPuzzleState](r, "jigsaw-puzzle:v1")
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if st == nil || st.Period != start {
		st = &jigsawPuzzleState{Period: start}
	}
	return st, nil
}

func (e *Engine) JigsawPuzzleProject(r *storage.Role) error {
	if Get(r, Key(2004, 8032)) == 0 {
		return nil
	}
	st, err := e.jigsawPuzzleState(r)
	if err != nil {
		return err
	}
	p, err := e.activityProgress(r, JigsawPuzzleActivityID)
	if err != nil {
		return err
	}
	r.Set(1332, JigsawPuzzleActivityID)
	var count int64
	for i, on := range st.Tiles {
		r.Set(Key(2332, int64(i+1)), on)
		if on {
			count++
		}
	}
	for i := int64(1); i <= 5; i++ {
		p.Progress[i] = count
	}
	for day := int64(1); day <= 6; day++ {
		if e.Sec() >= st.Period+(day-1)*86400 {
			p.Progress[100+day] = 1
		}
	}
	return saveActivityProgress(r, JigsawPuzzleActivityID, p)
}

func (e *Engine) JigsawPuzzleActivate(r *storage.Role, id, index int64) (any, error) {
	if id != JigsawPuzzleActivityID || index < 1 || index > 25 {
		return nil, Deny("invalid puzzle tile")
	}
	if _, err := e.genericDefinition(r, id); err != nil {
		return nil, err
	}
	if !e.activityOpen() {
		return nil, Deny("puzzle closed")
	}
	st, err := e.jigsawPuzzleState(r)
	if err != nil {
		return nil, err
	}
	if st.Tiles[index-1] {
		return nil, Deny("puzzle tile already active")
	}
	if err := Spend(r, 105004, 1); err != nil {
		return nil, err
	}
	st.Tiles[index-1] = true
	if err := writePrivate(r, "jigsaw-puzzle:v1", st); err != nil {
		return nil, err
	}
	if err := e.JigsawPuzzleProject(r); err != nil {
		return nil, err
	}
	return map[string]any{"activityId": id, "indexId": index}, nil
}

func decorateJigsawPuzzleDetail(d ActivityDefinition, detail map[string]any) {
	if d.ID != JigsawPuzzleActivityID {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	common["paramConfig"] = []any{map[string]any{"param": "MAGPIEBRIDGE_PUZZLE_COST", "value": "105004=1"}}
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		id := row["conditionId"].(int64)
		if id > 100 {
			row["extendParam"] = fmt.Sprintf("4|%d", id-100)
			row["title"] = "每日拼图材料"
			row["desc"] = "活动第 {0} 天可领取"
		} else {
			row["extendParam"] = "3|0"
			if id == 5 {
				row["extendParam"] = "3|1"
			}
			row["title"] = "鹊桥拼图"
			row["desc"] = "点亮 {0} 块拼图"
		}
	}
}
