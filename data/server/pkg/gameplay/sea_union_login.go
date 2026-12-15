package gameplay

import "shiguang/pkg/storage"

// Login restores an existing fleet even when new-voyage eligibility has changed.
// No guild or no fleet is a normal personal-sea login, not a refusal.
func (e *Engine) SeaUnionLogin(shared, unions, actor *storage.Role) (map[string]any, error) {
	if Get(actor, Key(2004, 6141)) == 0 {
		return nil, nil
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	g := registry.ForRole(actor.ID)
	if g == nil || g.Members[actor.ID].Account != actor.Account {
		return nil, nil
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, err
	}
	f := fleets[g.ID]
	if f == nil {
		return nil, nil
	}
	if err = e.seaUnionDepart(f, g); err != nil {
		if !IsRefusal(err) {
			return nil, err
		}
	} else if err = writePrivate(shared, seaUnionKey, fleets); err != nil {
		return nil, err
	}
	f, err = e.seaUnionRoll(shared, f)
	if err != nil {
		return nil, err
	}
	fleets[g.ID] = f
	if err = writePrivate(shared, seaUnionKey, fleets); err != nil {
		return nil, err
	}
	old, err := seaUnionOutstanding(shared, actor.ID)
	if err != nil {
		return nil, err
	}
	if old != nil {
		f = old
	}
	return f.view(actor.ID, e.Sec()*1000), nil
}
