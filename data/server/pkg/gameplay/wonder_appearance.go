package gameplay

import "shiguang/pkg/storage"

// WonderSkin includes default 0 and all Wonder rows, for unlocked main maps.
// Appearance selection never constructs a wonder or changes its effects.
func (e *Engine) SetWonderAppearance(r *storage.Role, id, mapID int64) error {
	if Get(r, Key(2004, 157)) == 0 {
		return Deny("wonder module locked")
	}
	row := e.Config.Get("MapType", mapID)
	if row == nil || row.N("map_type") != 0 || Get(r, Key(14020, mapID)) == 0 {
		return Deny("wonder map locked")
	}
	if id != 0 && (e.Config.Get("Wonder", id) == nil || Get(r, Key(16095, id)) == 0) {
		return Deny("wonder appearance locked")
	}
	r.Set(Key(3095, mapID), id)
	return nil
}
