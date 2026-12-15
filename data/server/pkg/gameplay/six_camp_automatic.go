package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) sixCampAutoSummonKinds(actor *storage.Role) []int64 {
	kinds := []int64{}
	for _, row := range e.Config.Tables["SoldierType"] {
		k := row.N("tid")
		tile := Get(actor, Key(44147, k))
		if e.Config.Get("SixCampTile", tile).N("city") != e.Config.Get("SixCampType", Get(actor, 26147)).N("city") || Get(actor, Key(38147, tile)) != Get(actor, 26147) {
			continue
		}
		if Get(actor, Key(31147, k)) != 0 && Get(actor, Key(37147, k)) == 0 && Get(actor, Key(20147, k)) > 0 && Get(actor, Key(20147, k)) == Get(actor, Key(2021, k)) && Get(actor, Key(19147, k)) < Get(actor, Key(23147, k)) {
			kinds = append(kinds, k)
		}
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	return kinds
}
func (e *Engine) SixCampAutoSummon(shared, actor *storage.Role, activityID, kind int64, enabled bool) (any, error) {
	if activityID != SixCampActivityID {
		return nil, Deny("six camp activity missing")
	}
	// Reuse entry, current union and synchronized military validation.
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID || v.Entered[actor.ID] != v.Unions[g.ID].Group || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp current entry required")
	}
	if e.Config.Get("SoldierType", kind) == nil || Get(actor, Key(20147, kind)) == 0 || Get(actor, Key(20147, kind)) != Get(actor, Key(2021, kind)) {
		return nil, Deny("six camp owned synchronized soldier required")
	}
	if err = e.SixCampProjectTiles(shared, actor, nil); err != nil {
		return nil, err
	}
	if enabled {
		homeCity := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
		for _, tile := range e.Config.Tables["SixCampTile"] {
			if tile.N("mapType") == 1 && tile.N("city") == homeCity && Get(actor, Key(38147, tile.N("tid"))) != Get(actor, 26147) {
				return nil, Deny("six camp home occupied")
			}
		}
	}
	if err = e.SixCampMilitarySync(actor); err != nil {
		return nil, err
	}
	actor.Set(Key(31147, kind), enabled)
	if !enabled {
		actor.Set(Key(32147, kind), false)
	}
	if err = e.SixCampMilitarySync(actor); err != nil {
		return nil, err
	}
	return nil, nil
}

func (e *Engine) sixCampAutoWorldMilitarySync(shared, actor *storage.Role) error {
	for _, kind := range e.Config.Tables["SoldierType"] {
		if Get(actor, Key(31147, kind.N("tid"))) != 0 {
			if err := e.SixCampProjectTiles(shared, actor, nil); err != nil {
				return err
			}
			break
		}
	}
	return e.SixCampMilitarySync(actor)
}
