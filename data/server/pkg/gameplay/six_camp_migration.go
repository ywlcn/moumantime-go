package gameplay

import "shiguang/pkg/storage"

// Repairs only missing/invalid native map positions in an existing snapshot.
// Does not grant soldiers, settle reserves, or move an existing valid position.
func (e *Engine) SixCampRepairSoldierHomes(actor *storage.Role) error {
	for _, kindRow := range e.Config.Tables["SoldierType"] {
		kind := kindRow.N("tid")
		if e.Config.Get("Soldier", Get(actor, Key(20147, kind))) == nil {
			continue
		}
		if tile := e.Config.Get("SixCampTile", Get(actor, Key(44147, kind))); tile != nil && tile.N("mapType") == 1 {
			continue
		}
		camp := e.Config.Get("SixCampType", Get(actor, 26147))
		if camp == nil {
			return Deny("six camp soldier camp missing")
		}
		var home int64
		for _, tile := range e.Config.Tables["SixCampTile"] {
			if tile.N("mapType") == 1 && tile.N("city") == camp.N("city") && (home == 0 || tile.N("tid") < home) {
				home = tile.N("tid")
			}
		}
		if home == 0 {
			return Deny("six camp soldier home missing")
		}
		actor.Set(Key(44147, kind), home)
		actor.Set(Key(37147, kind), 0)
	}
	return nil
}
