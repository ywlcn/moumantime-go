package gameplay

import "shiguang/pkg/storage"

// PublicCar exposes only the persisted base-car snapshot consumed by OtherCar.
// Rune instances and historical extParam snapshots require separate evidence.
func (e *Engine) PublicCar(r *storage.Role) (map[string]any, error) {
	if Get(r, Key(2004, 164)) == 0 {
		return nil, Deny("car is locked")
	}
	if Get(r, Key(2004, 2047)) > 0 || Get(r, 5121) > 0 {
		return nil, Deny("public rune snapshot is not supported")
	}
	car, star, lv := Get(r, 2098), Get(r, 3098), Get(r, 4098)
	if e.Config.Get("Car", car) == nil || Get(r, Key(1098, car)) == 0 {
		return nil, Deny("no valid equipped car")
	}
	if e.carLevel(r) == nil {
		return nil, Deny("invalid car progression")
	}
	list := []any{}
	for _, row := range e.Config.Tables["Car"] {
		id := row.N("tid")
		if Get(r, Key(1098, id)) == 0 {
			continue
		}
		level := Get(r, Key(5098, id))
		if level <= 0 || level > row.N("max_level") {
			return nil, Deny("invalid owned car level")
		}
		list = append(list, map[string]any{"car": id, "lv": level})
	}
	return map[string]any{"car": car, "star": star, "lv": lv, "carList": list}, nil
}
