package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Native _runTasks reads three slots (0..2) and per-task initial counters.
// Configuration-order refill is a local policy; the original server order is unknown.
func (e *Engine) TangMarketTasksRefresh(r *storage.Role) error {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil
	}
	used := map[int64]bool{}
	for slot := int64(0); slot < 3; slot++ {
		if id := Get(r, Key(10135, slot)); id > 0 {
			used[id] = true
		}
	}
	for slot := int64(0); slot < 3; slot++ {
		id := Get(r, Key(10135, slot))
		if id == 0 {
			for _, row := range e.Config.Tables["TangMarketTask"] {
				tid := row.N("tid")
				if used[tid] || state(r)[fmt.Sprintf("tang:task-claimed:%d", tid)] != 0 {
					continue
				}
				id = tid
				used[id] = true
				r.Set(Key(10135, slot), id)
				initial := int64(0)
				if e.Config.Get("TangMarketTaskType", row.N("type")).B("reset_count") {
					var err error
					initial, err = e.Value(r, row["need_con"])
					if err != nil {
						return err
					}
				}
				r.Set(Key(11135, id), initial)
				break
			}
		}
		if id == 0 {
			continue
		}
		row := e.Config.Get("TangMarketTask", id)
		if row == nil {
			return Deny("invalid tang task state")
		}
		done, err := e.Check(r, row["need_con"], Get(r, Key(11135, id)))
		if err != nil {
			return err
		}
		r.Set(Key(12135, id), done)
	}
	return nil
}

func (e *Engine) TangMarketTasks(r *storage.Role, op string, id int64) (any, error) {
	c := songAutoClone(r)
	out, err := e.tangMarketTasks(c, op, id)
	if err != nil {
		return nil, err
	}
	*r = *c
	return out, nil
}

func (e *Engine) tangMarketTasks(r *storage.Role, op string, id int64) (any, error) {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil, Deny("tang market locked")
	}
	if err := e.TangMarketTasksRefresh(r); err != nil {
		return nil, err
	}
	award := NewAward()
	if op == "getTaskStageAward" {
		row := e.Config.Get("TangMarketTaskStage", id)
		if row == nil || id != Get(r, 13135)+1 || Get(r, 14135) < row.N("task_count") {
			return nil, Deny("tang task stage unavailable")
		}
		items, counts := row.A("award_items"), row.A("award_counts")
		if len(items) == 0 || len(items) != len(counts) {
			return nil, Deny("invalid tang stage award")
		}
		for i := range items {
			if err := e.Grant(r, award, gameconfig.Number(items[i]), gameconfig.Number(counts[i])); err != nil {
				return nil, err
			}
		}
		r.Set(13135, id)
		return award, nil
	}
	if op != "setTaskFull" && op != "getTaskAward" && op != "getAllTaskAward" {
		return nil, Deny("unknown tang task operation")
	}
	var slots []int64
	for slot := int64(0); slot < 3; slot++ {
		tid := Get(r, Key(10135, slot))
		if tid > 0 && (op == "getAllTaskAward" || id == tid) && Get(r, Key(12135, tid)) != 0 {
			slots = append(slots, slot)
		}
	}
	if len(slots) == 0 {
		return nil, Deny("tang task not complete or not active")
	}
	if op == "setTaskFull" {
		return map[string]any{}, nil
	}
	for _, slot := range slots {
		tid := Get(r, Key(10135, slot))
		row := e.Config.Get("TangMarketTask", tid)
		if state(r)[fmt.Sprintf("tang:task-claimed:%d", tid)] != 0 {
			return nil, Deny("tang task already claimed")
		}
		if err := e.Grant(r, award, row.N("award_item"), row.N("award_count")); err != nil {
			return nil, err
		}
		state(r)[fmt.Sprintf("tang:task-claimed:%d", tid)] = 1
		r.Set(Key(10135, slot), 0)
		r.Set(Key(12135, tid), false)
		if err := songCounter(r, 14135, 1); err != nil {
			return nil, err
		}
	}
	if err := e.TangMarketTasksRefresh(r); err != nil {
		return nil, err
	}
	if op == "getAllTaskAward" {
		return map[string]any{"awardData": award, "taskCount": len(slots)}, nil
	}
	return award, nil
}
