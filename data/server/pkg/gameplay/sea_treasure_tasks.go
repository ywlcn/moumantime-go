package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

//go:embed catalogs/sea_treasure_tasks.json
var seaTreasureTasksJSON []byte
var seaTreasureTasks = func() struct {
	Weekly, Daily               []int64
	WeeklyRewards, DailyRewards []ActivityPrize
} {
	var c struct {
		Weekly, Daily               []int64
		WeeklyRewards, DailyRewards []ActivityPrize
	}
	if err := json.Unmarshal(seaTreasureTasksJSON, &c); err != nil {
		panic(err)
	}
	for _, thresholds := range [][]int64{c.Weekly, c.Daily} {
		last := int64(0)
		for _, n := range thresholds {
			if n <= last {
				panic("invalid sea task thresholds")
			}
			last = n
		}
	}
	return c
}()

func seaTreasureTaskDefinition(d ActivityDefinition) ActivityDefinition {
	if d.ID != SeaTreasureActivityID {
		return d
	}
	d.Conditions = append([]ActivityObjective(nil), d.Conditions...)
	for group, thresholds := range [][]int64{seaTreasureTasks.Weekly, seaTreasureTasks.Daily} {
		rewards := seaTreasureTasks.WeeklyRewards
		if group == 1 {
			rewards = seaTreasureTasks.DailyRewards
		}
		slots := ActivitySlots{}
		for _, r := range rewards {
			slots = append(slots, []ActivityPrize{r})
		}
		for i, target := range thresholds {
			d.Conditions = append(d.Conditions, ActivityObjective{ID: 21000 + int64(group)*100 + int64(i), Type: 1, Target: target, Client: true, Normal: slots})
		}
	}
	return d
}

func (e *Engine) prepareSeaTreasureTasks(r *storage.Role, id int64, p *ActivityProgress) error {
	if id != SeaTreasureActivityID {
		return nil
	}
	st, err := e.seaTreasureState(r)
	if err != nil {
		return err
	}
	if p.Receipts == nil {
		p.Receipts = map[string]int64{}
	}
	if p.Receipts["sea:task-day"] != st.Day {
		for i := range seaTreasureTasks.Daily {
			key := objectiveKey(21100+int64(i), 0)
			delete(p.Claim, key)
			delete(p.Options, key)
		}
		p.Receipts["sea:task-day"] = st.Day
	}
	for i := range seaTreasureTasks.Weekly {
		p.Progress[21000+int64(i)] = st.WeeklyDraws
	}
	for i := range seaTreasureTasks.Daily {
		p.Progress[21100+int64(i)] = st.DailyDraws
	}
	return nil
}

func decorateSeaTreasureTasks(d ActivityDefinition, detail map[string]any) {
	if d.ID != SeaTreasureActivityID {
		return
	}
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, raw := range common["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		id := row["conditionId"].(int64)
		if id < 21000 || id >= 21200 {
			continue
		}
		row["title"] = "星海探宝"
		row["desc"] = "本期寻宝 {0} 次"
		if id >= 21100 {
			row["refresh"] = 1
			row["desc"] = "今日寻宝 {0} 次"
		}
		row["extendParam"] = fmt.Sprint(1)
	}
}
