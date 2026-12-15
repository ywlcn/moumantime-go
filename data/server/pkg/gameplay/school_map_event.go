package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// School tasks name the map event that should be on the school map while that
// task is current. The intro pair is not attached to a task: the school map
// points at them until the first star. Events stay at state 0 until then, so
// the map draws nothing and MapState refuses the click.
func (e *Engine) spawnSchoolMapEvents(r *storage.Role) {
	if Get(r, Key(2004, 3101)) == 0 {
		return
	}
	for _, id := range []int64{1404, 1405} {
		e.activateSchoolMapEvent(r, id)
	}
	current := Get(r, 10112)
	for _, task := range e.Config.Tables["SchoolTask"] {
		id := task.N("event")
		if id == 0 || task.N("tid") > current {
			continue
		}
		e.activateSchoolMapEvent(r, id)
	}
}

func (e *Engine) activateSchoolMapEvent(r *storage.Role, id int64) {
	if Get(r, Key(6010, id)) != 0 || Get(r, Key(23010, id)) != 0 {
		return
	}
	row := e.Config.Get("MapEvent", id)
	pos := []any(nil)
	if row != nil {
		pos = row.A("posList")
	}
	if row == nil || row.N("mapType") != 3 || len(pos) == 0 {
		return
	}
	r.Set(Key(6010, id), 1)
	if Get(r, Key(21010, id)) == 0 {
		r.Set(Key(21010, id), gameconfig.Number(pos[0]))
	}
	// The door fight reads this mission before it asks the server to resolve it.
	// Chapter 1 fight 101 is the weakest configured battle.
	if row.N("type") == 4 && Get(r, Key(19010, id)) == 0 {
		r.Set(Key(19010, id), 101)
	}
}

// SoldierEventFight resolves mapEvent.start for a type-4 event. The client
// sends only the event id; the appointment start uses the same route with a
// giant list. Winning moves the event to the reward state the claim button
// requires, and the animation reads these two counts.
func (e *Engine) SoldierEventFight(r *storage.Role, id int64) (map[string]any, error) {
	row := e.Config.Get("MapEvent", id)
	status := Get(r, Key(6010, id))
	if row == nil || row.N("type") != 4 || status == 0 || status == 4 || Get(r, Key(23010, id)) != 0 {
		return nil, Deny("soldier event not ready")
	}
	mission := Get(r, Key(19010, id))
	if mission == 0 {
		mission = 101
	}
	maxCount := int64(0)
	if fight := e.Config.Get("MissionFight", mission); fight != nil {
		for _, raw := range fight.A("soldier_count_list") {
			if n := gameconfig.Number(raw); n > 0 {
				maxCount += n
			}
		}
	}
	if maxCount <= 0 {
		maxCount = 1
	}
	if status != 3 {
		r.Set(Key(6010, id), 3)
	}
	return map[string]any{"maxCount": maxCount, "dieCount": maxCount}, nil
}

func (e *Engine) CommitSoldierEvent(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("MapEvent", id)
	if row == nil || row.N("type") != 4 || Get(r, Key(6010, id)) != 3 {
		return nil, Deny("soldier event not ready")
	}
	if Get(r, Key(23010, id)) != 0 {
		return NewAward(), nil
	}
	items, counts := row.A("award_item"), row.A("award_count")
	if len(items) != len(counts) {
		return nil, Deny("invalid event reward")
	}
	award := NewAward()
	for i, item := range items {
		if err := e.Grant(r, award, gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
	}
	r.Set(Key(6010, id), 4)
	r.Set(Key(23010, id), 1)
	return award, nil
}
