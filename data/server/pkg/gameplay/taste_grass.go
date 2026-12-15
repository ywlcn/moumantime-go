package gameplay

import "shiguang/pkg/storage"

// cfg556 reports completion only after the edible-rice success dialog closes.
// The client supplies no replayable input trace; accept this acknowledgement
// only for the server-triggered event, with a single durable starter reward.
func (e *Engine) FinishTasteGrass(r *storage.Role) error {
	event := Get(r, Key(6010, 11))
	if event < 1 || event > 4 {
		return Deny("taste grass event not started")
	}
	if Get(r, 3014) > 0 {
		return nil
	}
	if err := e.Grant(r, NewAward(), 110000, 1); err != nil {
		return err
	}
	r.Set(3014, true)
	return nil
}
