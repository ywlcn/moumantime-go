package gameplay

import "shiguang/pkg/storage"

// The recovered client starts and times these two story tasks locally and sends
// only the completion request. Local compatibility verifies current objectives;
// it does not invent an authoritative start time from this completion packet.
func (e *Engine) FinishTimeTask(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("TimeTask", id)
	if row == nil {
		return nil, Deny("unknown timed story task")
	}
	a := NewAward()
	if Get(r, Key(6011, id)) > 0 {
		reconcileFireStory(r)
		return a, nil
	}
	if err := e.timeTaskReady(r, id); err != nil {
		return nil, err
	}
	if err := e.grantLists(r, a, row.A("award_items"), row.A("award_values")); err != nil {
		return nil, err
	}
	r.Set(Key(6011, id), true)
	r.Set(Key(5011, id), 4)
	r.Set(Key(2011, id), 0)
	reconcileFireStory(r)
	return a, nil
}

// The original wood-fire client sets IGAME_GAME1 before task.finishTimeTask(1).
// Persist it from the authoritative completion, including older completed saves.
func reconcileFireStory(r *storage.Role) {
	if Get(r, Key(6011, 1)) > 0 {
		r.Set(1014, true)
	}
}

// The cold-story villagers hide every hunt animal until IGAME_GAME1. That flag
// is set by a client minigame timer, so a reloaded role can meet the wood-fire
// objectives, grow a story hunt, and still have no animal on the map. Publish
// the flag once the objectives are already true. The task reward stays unclaimed.
func (e *Engine) releaseStuckFireStory(r *storage.Role) {
	reconcileFireStory(r)
	if Get(r, 1014) > 0 {
		return
	}
	if err := e.timeTaskReady(r, 1); err != nil {
		return
	}
	r.Set(1014, true)
}

// Map events 100, 101 and 103 are the river, rain and flood sprites. They hide
// only after the river minigame sets IGAME_GAME2. That minigame is reached
// through a 10-minute task whose state lives on the client. When the state is
// lost, the sprites stay up while later guides continue. Retire them once the
// player has moved past that step, and also once the minigame flag is already
// set but the sprite was never advanced to finished.
func (e *Engine) reconcileRiverFlood(r *storage.Role) error {
	const (
		river = int64(100)
		rain  = int64(101)
		flood = int64(103)
	)
	active := false
	for _, id := range []int64{river, rain, flood} {
		status := Get(r, Key(6010, id))
		if status >= 1 && status <= 3 {
			active = true
			break
		}
	}
	if !active {
		return nil
	}
	if Get(r, 2014) == 0 {
		// Age 3 is the original client's login retirement. Before that, only a
		// task that was already issued and then lost (not the live 10-minute
		// run) may be closed from the objectives the player already met.
		if Get(r, 1007) < 3 {
			state := Get(r, Key(5011, 2))
			if state == 1 || state == 3 || Get(r, Key(6011, 2)) > 0 {
				return nil
			}
			if Get(r, Key(11010, 2044)) == 0 || Get(r, Key(11010, 2025)) == 0 {
				return nil
			}
			if err := e.timeTaskReady(r, 2); err != nil {
				return nil
			}
			if _, err := e.FinishTimeTask(r, 2); err != nil {
				return err
			}
		}
		r.Set(2014, true)
	}
	for _, id := range []int64{river, rain, flood} {
		status := Get(r, Key(6010, id))
		if status >= 1 && status <= 3 {
			r.Set(Key(6010, id), 4)
		}
	}
	return nil
}

func (e *Engine) timeTaskReady(r *storage.Role, id int64) error {
	if e.Config.Get("TimeTask", id) == nil {
		return Deny("unknown timed story task")
	}
	n := 0
	for _, condition := range e.Config.Tables["TimeTaskCon"] {
		if condition.N("task") != id {
			continue
		}
		n++
		if condition.B("reset_count") {
			return Deny("timed task baseline unavailable")
		}
		if err := e.Require(r, condition["need_con"], 0); err != nil {
			return err
		}
	}
	if n == 0 {
		return Deny("timed task objectives missing")
	}
	return nil
}
