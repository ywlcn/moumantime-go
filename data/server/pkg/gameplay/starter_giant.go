package gameplay

import "shiguang/pkg/storage"

// Compatibility rule: event 99's trigger skips when giant 102001 is owned,
// and the next age's guide requires that giant. The recovered reward lists
// omit the starter grant. Reconcile only after the warming event finishes
// and the fire story is done, either by claiming time task 1 or by the
// released fire flag. Do not replace existing progression.
func (e *Engine) reconcileStarterGiant(r *storage.Role) error {
	const marker = "starter-giant:v1"
	fireDone := Get(r, Key(6011, 1)) > 0 || Get(r, 1014) > 0
	if state(r)[marker] != 0 || !fireDone || Get(r, Key(6010, 99)) != 4 {
		return nil
	}
	if Get(r, Key(1022, 102001)) == 0 {
		if err := e.Grant(r, NewAward(), 102001, 1); err != nil {
			return err
		}
	}
	state(r)[marker] = 1
	return nil
}

// Guide 2016 plays story 904 (Shennong joins), after farm 401 unlock;
// Guide 2017 expects ownership of 102002. The recovered reward table omits
// the grant, so reconcile this documented compatibility rule for old saves.
func (e *Engine) reconcileFarmGiant(r *storage.Role) error {
	const marker = "farm-giant:v1"
	if state(r)[marker] != 0 || Get(r, Key(3020, 401)) == 0 || Get(r, Key(1012, 205)) == 0 || Get(r, Key(11010, 2016)) == 0 {
		return nil
	}
	if Get(r, Key(1022, 102002)) == 0 {
		if err := e.Grant(r, NewAward(), 102002, 1); err != nil {
			return err
		}
	}
	state(r)[marker] = 1
	return nil
}

// Guide 2020 plays story 1104: StoryRole 10 (Da Yu) joins after RiverGame.
// The recovered tables omit its grant. Require both durable completion flags;
// map-event retirement in later ages alone must never grant a story giant.
func (e *Engine) reconcileRiverGiant(r *storage.Role) error {
	const marker = "river-giant:v1"
	if state(r)[marker] != 0 || Get(r, 2014) == 0 || Get(r, Key(11010, 2020)) == 0 {
		return nil
	}
	if Get(r, Key(1022, 102003)) == 0 {
		if err := e.Grant(r, NewAward(), 102003, 1); err != nil {
			return err
		}
	}
	state(r)[marker] = 1
	return nil
}
